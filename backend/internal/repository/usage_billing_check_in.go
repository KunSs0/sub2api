package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// Balance reads here intentionally bypass the ordinary-balance cache. Grants and expiration
// can change spendable funds without changing (or invalidating) the ordinary balance.
func (r *userRepository) GetAPIUsageSpendableBalance(ctx context.Context, userID int64) (float64, error) {
	var balance, credit decimal.Decimal
	err := scanSingleRow(ctx, r.sql, `
		SELECT balance, COALESCE((
			SELECT SUM(remaining) FROM check_in_activity_credits
			WHERE user_id = users.id AND remaining > 0 AND expires_at > statement_timestamp()
		), 0)
		FROM users WHERE id = $1 AND deleted_at IS NULL
	`, []any{userID}, &balance, &credit)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}
	// A credit can fund new usage even if an older cash overdraft is outstanding;
	// it cannot be used to pay down that overdraft.
	if credit.IsPositive() {
		balance = decimal.Max(balance, decimal.Zero).Add(credit)
	}
	return balance.InexactFloat64(), nil
}

type checkInBillingUser struct {
	balance decimal.Decimal
	at      time.Time
	day     string
	track   bool
}

func lockCheckInBillingUser(ctx context.Context, tx *sql.Tx, userID int64) (checkInBillingUser, error) {
	var u checkInBillingUser
	err := tx.QueryRowContext(ctx, `SELECT balance FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&u.balance)
	if errors.Is(err, sql.ErrNoRows) {
		return u, service.ErrUserNotFound
	}
	if err != nil {
		return u, err
	}
	// Query the clock in a separate statement AFTER the lock. Statement/transaction
	// start times could predate midnight if the transaction had to wait for this lock.
	// First activation persists while paused: count on days starting paused and
	// later resuming, without synthesizing any pre-activation historic spending.
	if err := tx.QueryRowContext(ctx, `
		SELECT clock_timestamp(), COALESCE((
			SELECT enabled OR first_effective_date IS NOT NULL FROM check_in_activity_control WHERE id = 1
		), false)
	`).Scan(&u.at, &u.track); err != nil {
		return u, err
	}
	u.day = u.at.In(timezone.Location()).Format(time.DateOnly)
	return u, nil
}

type checkInCreditAmount struct {
	ID     int64           `json:"id"`
	Amount decimal.Decimal `json:"amount"`
}

func loadCheckInCredits(ctx context.Context, tx *sql.Tx, userID int64, user checkInBillingUser) ([]checkInCreditAmount, error) {
	// Grants cannot exist before the first activation. A later pause does not
	// clear the activation marker, so existing credits remain spendable.
	if !user.track {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, remaining FROM check_in_activity_credits
		WHERE user_id = $1 AND remaining > 0 AND expires_at > $2
		ORDER BY expires_at, id
	`, userID, user.at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var credits []checkInCreditAmount
	for rows.Next() {
		var c checkInCreditAmount
		if err := rows.Scan(&c.ID, &c.Amount); err != nil {
			return nil, err
		}
		credits = append(credits, c)
	}
	return credits, rows.Err()
}

// takeCheckInCredits modifies the in-memory funding buckets in expiry order.
// The caller holds the common users lock until all allocations are persisted.
func takeCheckInCredits(credits []checkInCreditAmount, cost decimal.Decimal) (decimal.Decimal, []checkInCreditAmount) {
	var used []checkInCreditAmount
	for i := range credits {
		if !cost.IsPositive() {
			break
		}
		c := &credits[i]
		if !c.Amount.IsPositive() {
			continue
		}
		portion := decimal.Min(cost, c.Amount)
		used = append(used, checkInCreditAmount{ID: c.ID, Amount: portion})
		c.Amount = c.Amount.Sub(portion)
		cost = cost.Sub(portion)
	}
	return cost, used
}

func updateCheckInCredits(ctx context.Context, tx *sql.Tx, userID int64, changes []checkInCreditAmount) error {
	if len(changes) == 0 {
		return nil
	}
	encoded, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE check_in_activity_credits AS c SET remaining = c.remaining + d.amount
		FROM jsonb_to_recordset($1::jsonb) AS d(id bigint, amount numeric)
		WHERE c.id = d.id AND c.user_id = $2
		AND c.remaining + d.amount BETWEEN 0 AND c.amount
	`, string(encoded), userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != int64(len(changes)) {
		return errors.New("check-in credit update did not match all sources")
	}
	return nil
}

type checkInDebit struct {
	RequestID string          `json:"request_id"`
	APIKeyID  int64           `json:"api_key_id"`
	Activity  decimal.Decimal `json:"activity_spent"`
	Ordinary  decimal.Decimal `json:"ordinary_spent"`
	Overdraft decimal.Decimal `json:"overdraft"`
}

func saveCheckInDebits(ctx context.Context, tx *sql.Tx, u checkInBillingUser, userID int64, debits []checkInDebit) error {
	if len(debits) == 0 {
		return nil
	}
	encoded, err := json.Marshal(debits)
	if err != nil {
		return err
	}
	// Do not suppress a ledger key conflict independently of the request dedupe;
	// that could commit a debit with no matching ledger row.
	_, err = tx.ExecContext(ctx, `
		WITH debits AS (
			INSERT INTO check_in_activity_billing_debits
				(request_id, api_key_id, user_id, business_date, activity_spent, ordinary_spent, overdraft)
			SELECT d.request_id, d.api_key_id, $2, $3::date, d.activity_spent, d.ordinary_spent, d.overdraft
			FROM jsonb_to_recordset($1::jsonb) AS d(request_id text, api_key_id bigint,
				activity_spent numeric, ordinary_spent numeric, overdraft numeric)
			RETURNING ordinary_spent
		)
		INSERT INTO check_in_activity_usage_daily AS daily (user_id, business_date, ordinary_spent)
		SELECT $2, $3::date, SUM(ordinary_spent) FROM debits WHERE $4::boolean HAVING SUM(ordinary_spent) > 0
		ON CONFLICT (user_id,business_date) DO UPDATE
		SET ordinary_spent = daily.ordinary_spent + EXCLUDED.ordinary_spent
	`, string(encoded), userID, u.day, u.track)
	return err
}

type checkInBalanceCharge struct {
	cmd    *service.UsageBillingCommand
	result *service.UsageBillingApplyResult
}

// Both Apply and ApplyBatch call this after claiming their request keys. Batch order
// determines which requests consume the remaining ordinary funds before overdraft.
func applyCheckInBalanceCharges(ctx context.Context, tx *sql.Tx, userID int64, charges []checkInBalanceCharge) error {
	u, err := lockCheckInBillingUser(ctx, tx, userID)
	if err != nil {
		return err
	}
	credits, err := loadCheckInCredits(ctx, tx, userID, u)
	if err != nil {
		return err
	}
	original := append([]checkInCreditAmount(nil), credits...)
	balance := u.balance
	var debits []checkInDebit
	for _, charge := range charges {
		cost := usageBillingAmount(charge.cmd.BalanceCost)
		cash, _ := takeCheckInCredits(credits, cost)
		activity := cost.Sub(cash)
		ordinary := decimal.Min(cash, decimal.Max(balance, decimal.Zero))
		overdraft := cash.Sub(ordinary)
		balance = balance.Sub(cash)
		current, cashCharged := balance.InexactFloat64(), cash.InexactFloat64()
		charge.result.NewBalance = &current
		charge.result.CashCharged = &cashCharged
		charge.result.BalanceOverdrafted = overdraft.IsPositive()
		if u.track || activity.IsPositive() {
			debits = append(debits, checkInDebit{RequestID: charge.cmd.RequestID, APIKeyID: charge.cmd.APIKeyID,
				Activity: activity, Ordinary: ordinary, Overdraft: overdraft})
		}
	}
	var changes []checkInCreditAmount
	for i, c := range credits {
		if !c.Amount.Equal(original[i].Amount) {
			changes = append(changes, checkInCreditAmount{ID: c.ID, Amount: c.Amount.Sub(original[i].Amount)})
		}
	}
	if err := updateCheckInCredits(ctx, tx, userID, changes); err != nil {
		return err
	}
	if !balance.Equal(u.balance) {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET balance = $1, updated_at = NOW() WHERE id = $2`, balance, userID); err != nil {
			return err
		}
	}
	return saveCheckInDebits(ctx, tx, u, userID, debits)
}
