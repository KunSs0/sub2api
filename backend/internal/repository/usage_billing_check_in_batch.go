package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

func reserveCheckInBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	hold, _, err := batchImageAmounts(cmd)
	if err != nil || !hold.IsPositive() {
		return nil, err
	}
	u, err := lockCheckInBillingUser(ctx, tx, cmd.UserID)
	if err != nil {
		return nil, err
	}
	if err := checkBatchImageTerminalClaims(ctx, tx, cmd, false, false); err != nil {
		return nil, err
	}
	credits, err := loadCheckInCredits(ctx, tx, cmd.UserID, u)
	if err != nil {
		return nil, err
	}
	cash, used := takeCheckInCredits(credits, hold)
	if cash.IsPositive() && cash.GreaterThan(u.balance) {
		return nil, service.ErrBatchImageInsufficientBalance
	}
	encoded, err := json.Marshal(used)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO check_in_activity_batch_holds (batch_id, api_key_id, user_id, cash_held, credits, status)
		VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5::jsonb, 'null'::jsonb), '[]'::jsonb), 'held')
	`, cmd.BatchID, cmd.APIKeyID, cmd.UserID, cash, string(encoded)); err != nil {
		return nil, err
	}
	for i := range used {
		used[i].Amount = used[i].Amount.Neg()
	}
	if err := updateCheckInCredits(ctx, tx, cmd.UserID, used); err != nil {
		return nil, err
	}
	return moveBatchImageCash(ctx, tx, cmd.UserID, cash.Neg(), cash)
}

func captureCheckInBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	return settleCheckInBatchImageBalance(ctx, tx, cmd, true)
}

func releaseCheckInBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand) (*service.BatchImageBalanceHoldResult, error) {
	return settleCheckInBatchImageBalance(ctx, tx, cmd, false)
}

func batchImageAmounts(cmd *service.BatchImageBalanceHoldCommand) (hold, actual decimal.Decimal, err error) {
	if math.IsNaN(cmd.HoldAmount) || math.IsInf(cmd.HoldAmount, 0) || cmd.HoldAmount < 0 ||
		math.IsNaN(cmd.ActualAmount) || math.IsInf(cmd.ActualAmount, 0) || cmd.ActualAmount < 0 {
		return decimal.Zero, decimal.Zero, errors.New("invalid batch image billing amount")
	}
	return usageBillingAmount(cmd.HoldAmount).Round(8), usageBillingAmount(cmd.ActualAmount).Round(8), nil
}

func settleCheckInBatchImageBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand, capture bool) (*service.BatchImageBalanceHoldResult, error) {
	hold, actual, err := batchImageAmounts(cmd)
	if err != nil {
		return nil, err
	}
	if !capture {
		actual = decimal.Zero
	}
	if actual.GreaterThan(hold) {
		return nil, service.ErrBatchImageSettlementCostExceedsHold
	}
	if !hold.IsPositive() {
		return nil, nil
	}
	u, err := lockCheckInBillingUser(ctx, tx, cmd.UserID)
	if err != nil {
		return nil, err
	}
	var actualUser int64
	var cashHeld decimal.Decimal
	var encoded []byte
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, cash_held, credits, status FROM check_in_activity_batch_holds
		WHERE batch_id = $1 AND api_key_id = $2
	`, cmd.BatchID, cmd.APIKeyID).Scan(&actualUser, &cashHeld, &encoded, &status)
	var credits []checkInCreditAmount
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// Before this migration only cash could be held. Existing holds are identified
		// by their original successful request claim, even if dedupe was archived.
		held, err := batchImageHoldClaimExists(ctx, tx, service.BatchImageHoldRequestID(cmd.BatchID), cmd.APIKeyID)
		if err != nil {
			return nil, err
		}
		if !held {
			if capture {
				return nil, errors.New("batch image balance was never reserved")
			}
			return nil, nil
		}
		if err := checkBatchImageTerminalClaims(ctx, tx, cmd, true, capture); err != nil {
			return nil, err
		}
		cashHeld = hold
	case err != nil:
		return nil, err
	default:
		if actualUser != cmd.UserID || status != "held" {
			return nil, service.ErrUsageBillingRequestConflict
		}
		if err := json.Unmarshal(encoded, &credits); err != nil {
			return nil, err
		}
		knownHold := cashHeld
		for _, credit := range credits {
			knownHold = knownHold.Add(credit.Amount)
		}
		if !knownHold.Equal(hold) {
			return nil, service.ErrUsageBillingRequestConflict
		}
	}
	// A capture consumes held credits first, in the same expiry order as reserve.
	// Unused credits go back to their original grants, even if expired meanwhile;
	// restoring their remaining amount never extends their validity.
	cashSpent, _ := takeCheckInCredits(credits, actual)
	activitySpent := actual.Sub(cashSpent)
	var refund []checkInCreditAmount
	for _, c := range credits {
		if c.Amount.IsPositive() {
			refund = append(refund, c)
		}
	}
	if err := updateCheckInCredits(ctx, tx, cmd.UserID, refund); err != nil {
		return nil, err
	}
	result, err := moveBatchImageCash(ctx, tx, cmd.UserID, cashHeld.Sub(cashSpent), cashHeld.Neg())
	if err != nil {
		return nil, err
	}
	if status == "held" {
		newStatus := "released"
		if capture {
			newStatus = "captured"
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE check_in_activity_batch_holds SET status = $1 WHERE batch_id = $2 AND api_key_id = $3
		`, newStatus, cmd.BatchID, cmd.APIKeyID); err != nil {
			return nil, err
		}
	}
	if capture && actual.IsPositive() {
		if u.track || activitySpent.IsPositive() {
			if err := saveCheckInDebits(ctx, tx, u, cmd.UserID, []checkInDebit{{
				RequestID: cmd.RequestID, APIKeyID: cmd.APIKeyID, Activity: activitySpent, Ordinary: cashSpent,
			}}); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

// Complementary terminal operations must be mutually exclusive even though they
// use separate request IDs. Under the user lock, a READ COMMITTED check sees the
// winning operation's committed request claim. A new hold additionally stores its
// own terminal state so it does not rely on retention of those keys.
func checkBatchImageTerminalClaims(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand, settling, capture bool) error {
	if !settling || !capture {
		exists, err := batchImageHoldClaimExists(ctx, tx, service.BatchImageCaptureRequestID(cmd.BatchID), cmd.APIKeyID)
		if err != nil {
			return err
		}
		if exists {
			return service.ErrUsageBillingRequestConflict
		}
	}
	if !settling || capture {
		exists, err := batchImageHoldClaimExists(ctx, tx, service.BatchImageReleaseRequestID(cmd.BatchID), cmd.APIKeyID)
		if err != nil {
			return err
		}
		if exists {
			return service.ErrUsageBillingRequestConflict
		}
	}
	return nil
}

func moveBatchImageCash(ctx context.Context, tx *sql.Tx, userID int64, balanceDelta, frozenDelta decimal.Decimal) (*service.BatchImageBalanceHoldResult, error) {
	var balance, frozen float64
	var err error
	if balanceDelta.IsZero() && frozenDelta.IsZero() {
		err = tx.QueryRowContext(ctx, `SELECT balance, frozen_balance FROM users WHERE id = $1`, userID).Scan(&balance, &frozen)
	} else {
		err = tx.QueryRowContext(ctx, `
			UPDATE users SET balance = balance + $1, frozen_balance = COALESCE(frozen_balance, 0) + $2, updated_at = NOW()
			WHERE id = $3 AND COALESCE(frozen_balance, 0) + $2 >= 0
			RETURNING balance, frozen_balance
		`, balanceDelta, frozenDelta, userID).Scan(&balance, &frozen)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("batch image frozen balance is insufficient")
	}
	if err != nil {
		return nil, err
	}
	return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
}
