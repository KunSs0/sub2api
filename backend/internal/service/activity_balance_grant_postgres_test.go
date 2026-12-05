package service

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestActivityBalanceGrantPostgresBackfillAndReplay(t *testing.T) {
	ctx, db := newCheckInPostgresTestDB(t)
	exec := func(query string) {
		t.Helper()
		_, err := db.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	exec(`UPDATE users SET balance = 50, total_recharged = 70 WHERE id = 1;
		INSERT INTO check_in_activity_credits (user_id, business_date, kind, amount, remaining, granted_at, expires_at)
		VALUES (1, '2025-01-01', 'fixed', 0.75, 0, '2025-01-01 00:00+00', '2025-01-08 00:00+00');
		INSERT INTO promo_codes (id, code) VALUES (1, 'TRACKED'), (2, 'EMPTY'), (3, 'NEW');
		INSERT INTO promo_code_usages (id, promo_code_id, user_id, bonus_amount, used_at)
		VALUES (101, 1, 1, 0.12345678, '2025-01-01 00:00+00'), (102, 2, 1, 0, '2025-01-01 00:00+00');
		INSERT INTO payment_orders (id, user_id, order_type, amount, pay_amount, bonus_amount, status, recharge_code,
			paid_at, completed_at, expires_at) VALUES
			(201, 1, 'balance', 12, 10, 2, 'REFUNDED', 'PAY-201', '2025-01-01 00:00+00', '2025-01-02 00:00+00', NOW()),
			(202, 1, 'balance', 24, 20, 4, 'FAILED', 'PAY-202', '2025-01-02 00:00+00', NULL, NOW()),
			(203, 1, 'balance', 36, 30, 6, 'PAID', 'PAY-203', '2025-01-02 00:00+00', NULL, NOW()),
			(204, 1, 'balance', 48, 40, 8, 'PENDING', 'PAY-204', NULL, NULL, NOW()),
			(205, 1, 'subscription', 60, 50, 10, 'COMPLETED', '', '2025-01-02 00:00+00', '2025-01-02 00:00+00', NOW());
		INSERT INTO redeem_codes (code, value, status, used_by, used_at) VALUES
			('PAY-202', 24, 'used', 1, '2025-01-03 00:00+00'), ('PAY-203', 36, 'unused', NULL, NULL),
			('PAY-204', 48, 'used', 1, '2025-01-03 00:00+00');`)
	applyCheckInTestMigrations(t, ctx, db, "254_activity_balance_grants.sql")
	// Unspent activity credit becomes ordinary balance exactly once when the
	// separate activity bucket is retired.
	exec(`UPDATE check_in_activity_credits SET amount = 3, remaining = 3 WHERE user_id = 1`)
	applyCheckInTestMigrations(t, ctx, db, "258_check_in_rewards_to_main_balance.sql")
	var convertedBalance, convertedRemaining string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id = 1`).Scan(&convertedBalance))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT remaining::text FROM check_in_activity_credits WHERE user_id = 1`).Scan(&convertedRemaining))
	require.Equal(t, "53.00000000", convertedBalance, "unspent activity credit moved to the main balance")
	require.Equal(t, "0.00000000", convertedRemaining, "activity credit must not remain spendable")
	exec(`UPDATE check_in_activity_credits SET amount = 0.75, remaining = 0`)
	applyCheckInTestMigrations(t, ctx, db, "258_check_in_rewards_to_main_balance.sql")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id = 1`).Scan(&convertedBalance))
	require.Equal(t, "53.00000000", convertedBalance, "re-running the migration must not credit again")
	exec(`UPDATE users SET balance = 50 WHERE id = 1`)
	svc := NewActivityBalanceGrantService(db)
	first, err := svc.List(ctx, ActivityBalanceGrantFilter{PageSize: 2})
	require.NoError(t, err)
	require.EqualValues(t, 4, first.Total)
	require.Len(t, first.Items, 2)
	require.Equal(t, "202", first.Items[0].SourceNo, "an already credited recharge with failed completion is a grant")
	require.Equal(t, "4", first.Items[0].Amount)
	require.Equal(t, "2025-01-03", first.Items[0].GrantedAt.UTC().Format(time.DateOnly))
	require.Equal(t, "201", first.Items[1].SourceNo, "refunded order without a redeem row retains its grant")
	second, err := svc.List(ctx, ActivityBalanceGrantFilter{Page: 2, PageSize: 2})
	require.NoError(t, err)
	require.Len(t, second.Items, 2)
	require.Greater(t, second.Items[0].ID, second.Items[1].ID, "equal timestamps are ordered by descending ID")
	historical, err := svc.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_fixed", SourceNo: "1:2025-01-01", UserID: 1})
	require.NoError(t, err)
	require.Len(t, historical.Items, 1)
	require.Equal(t, "0.75", historical.Items[0].Amount, "backfill uses original amount, not remaining credit")
	require.NotNil(t, historical.Items[0].ExpiresAt)
	// Check-in rewards now credit the ordinary balance, idempotently per receipt.
	award := func(date string) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := grantCheckInReward(ctx, tx, 1, date, "fixed", 80, time.Now().UTC()); err != nil {
			return err
		}
		return tx.Commit()
	}
	require.NoError(t, award("2025-01-02"))
	require.NoError(t, award("2025-01-02"))
	var grantedBalance string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id = 1`).Scan(&grantedBalance))
	require.Equal(t, "50.80000000", grantedBalance, "a check-in receipt credits the main balance exactly once")
	_, err = db.ExecContext(ctx, `UPDATE users SET balance = 50 WHERE id = 1`)
	require.NoError(t, err)
	promo, err := svc.List(ctx, ActivityBalanceGrantFilter{Cause: "promo_code"})
	require.NoError(t, err)
	require.Len(t, promo.Items, 1)
	require.Equal(t, "0.12345678", promo.Items[0].Amount)
	var cash, recharged string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text, total_recharged::text FROM users WHERE id = 1`).Scan(&cash, &recharged))
	require.Equal(t, "50.00000000", cash)
	require.Equal(t, "70.00000000", recharged)

	exec(`BEGIN;
		UPDATE redeem_codes SET status = 'used', used_by = 1, used_at = '2025-01-04 00:00+00' WHERE code = 'PAY-203';
		INSERT INTO promo_code_usages (id, promo_code_id, user_id, bonus_amount) VALUES (103, 3, 2, 1.25);
		ROLLBACK;`)
	unchanged, err := svc.List(ctx, ActivityBalanceGrantFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 5, unchanged.Total, "source rollback also rolls back receipts")
	exec(`UPDATE redeem_codes SET status = 'used', used_by = 1, used_at = '2025-01-04 00:00+00' WHERE code = 'PAY-203';
		INSERT INTO promo_code_usages (id, promo_code_id, user_id, bonus_amount) VALUES (103, 3, 2, 1.25);
		UPDATE payment_orders SET status = 'REFUNDED', completed_at = NOW() WHERE id = 203;
		DELETE FROM promo_code_usages WHERE id = 103;`)
	for _, f := range []ActivityBalanceGrantFilter{{Cause: "recharge_bonus", SourceNo: "203"}, {Cause: "promo_code", SourceNo: "103", UserID: 2}} {
		got, err := svc.List(ctx, f)
		require.NoError(t, err)
		require.Len(t, got.Items, 1)
		require.Equal(t, ActivityBalanceTypeOrdinary, got.Items[0].BalanceType)
		require.Nil(t, got.Items[0].ExpiresAt)
	}

	grant := ActivityBalanceGrantInput{
		UserID: 1, Cause: "future_grant", SourceNo: "campaign:1", Amount: decimal.NewFromInt(3),
		BalanceType: ActivityBalanceTypeOrdinary, GrantedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
	credit := func(ctx context.Context, tx *sql.Tx, g ActivityBalanceGrantInput) error {
		_, err := tx.ExecContext(ctx, `UPDATE users SET balance = balance + $1 WHERE id = $2`, g.Amount.String(), g.UserID)
		return err
	}
	apply := func(g ActivityBalanceGrantInput, write func(context.Context, *sql.Tx, ActivityBalanceGrantInput) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := GrantActivityBalance(ctx, tx, g, write); err != nil {
			return err
		}
		return tx.Commit()
	}
	failed := errors.New("simulated credit failure")
	require.ErrorIs(t, apply(grant, func(context.Context, *sql.Tx, ActivityBalanceGrantInput) error { return failed }), failed)
	missing, err := svc.List(ctx, ActivityBalanceGrantFilter{Cause: grant.Cause, SourceNo: grant.SourceNo})
	require.NoError(t, err)
	require.Empty(t, missing.Items)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range cap(results) {
		wg.Go(func() { results <- apply(grant, credit) })
	}
	wg.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	replay := grant
	replay.GrantedAt = replay.GrantedAt.Add(time.Hour)
	require.NoError(t, apply(replay, credit))
	changed := grant
	changed.Amount = decimal.NewFromInt(9)
	require.ErrorContains(t, apply(changed, credit), "source conflicts")
	changed = grant
	changed.UserID = 2
	require.ErrorContains(t, apply(changed, credit), "source conflicts")
	current, err := svc.List(ctx, ActivityBalanceGrantFilter{UserID: 1, Cause: grant.Cause, SourceNo: grant.SourceNo})
	require.NoError(t, err)
	require.Len(t, current.Items, 1)
	require.True(t, grant.GrantedAt.Equal(current.Items[0].GrantedAt))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text, total_recharged::text FROM users WHERE id = 1`).Scan(&cash, &recharged))
	require.Equal(t, "53.00000000", cash)
	require.Equal(t, "70.00000000", recharged)
}
