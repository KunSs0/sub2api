package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func newCheckInPostgresTestDB(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("CHECK_IN_TEST_DSN")
	if dsn == "" {
		t.Skip("CHECK_IN_TEST_DSN not set; use a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { base.Close() })
	schema := fmt.Sprintf("check_in_test_%d", time.Now().UnixNano())
	_, err = base.ExecContext(ctx, `CREATE SCHEMA `+pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec(`DROP SCHEMA ` + pq.QuoteIdentifier(schema) + ` CASCADE`) })
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Contains(t, []string{"postgres", "postgresql"}, u.Scheme, "CHECK_IN_TEST_DSN must be a postgres URL")
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.ExecContext(ctx, `CREATE TABLE users (id BIGINT PRIMARY KEY, email TEXT NOT NULL, status TEXT NOT NULL, deleted_at TIMESTAMPTZ,
			balance NUMERIC(20,8) NOT NULL DEFAULT 0, total_recharged NUMERIC(20,8) NOT NULL DEFAULT 0, updated_at TIMESTAMPTZ);
		CREATE TABLE redeem_codes (id BIGSERIAL PRIMARY KEY, code VARCHAR(32) NOT NULL UNIQUE, type TEXT NOT NULL DEFAULT 'balance',
			value NUMERIC(20,8) NOT NULL, status TEXT NOT NULL DEFAULT 'unused', used_at TIMESTAMPTZ, used_by BIGINT);
		INSERT INTO users (id, email, status) VALUES (1, 'first@example.test', 'active'), (2, 'second@example.test', 'active'), (3, 'third@example.test', 'active');`)
	require.NoError(t, err)
	applyCheckInTestMigrations(t, ctx, db, "033_add_promo_codes.sql", "092_payment_orders.sql", "241_add_payment_order_bonus_amount.sql", "253_check_in_activity.sql")
	return ctx, db
}

func applyCheckInTestMigrations(t *testing.T, ctx context.Context, db *sql.DB, names ...string) {
	t.Helper()
	for _, name := range names {
		migration, err := os.ReadFile("../../migrations/" + name)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(migration))
		require.NoError(t, err, name)
	}
}

func TestCheckInPostgresLifecycle(t *testing.T) {
	ctx, db := newCheckInPostgresTestDB(t)
	exec := func(q string, params ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, params...)
		require.NoError(t, err)
	}
	applyCheckInTestMigrations(t, ctx, db, "254_activity_balance_grants.sql", "255_check_in_immediate_activation.sql", "256_check_in_live_rules.sql", "257_check_in_prior_day_rebate.sql", "258_check_in_rewards_to_main_balance.sql")

	svc := NewCheckInActivityService(db)
	grants := NewActivityBalanceGrantService(db)
	loc := timezone.Location()
	dateAt := func(day int) time.Time { return time.Date(2026, 12, day, 11, 25, 0, 0, loc) }
	now := dateAt(2) // First activation is on a Wednesday.
	svc.clock = func(context.Context, *sql.Tx) (time.Time, error) { return now, nil }
	state, err := svc.Config(ctx)
	require.NoError(t, err)
	require.False(t, state.Enabled)
	require.Equal(t, defaultCheckInConfig(), state.Current)
	cfg := state.Current
	cfg.Enabled = true
	cfg.BudgetAlertCents = 1
	state, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, cfg, state.Current)
	status, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.CanSign, "first activation must not wait until Monday")
	status, err = svc.Sign(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, "2026-11-30", status.WeekStart)
	require.Equal(t, []string{"2026-12-02"}, status.SignedDates)
	require.Positive(t, status.TodayFixedCents)

	now = dateAt(7)
	status, err = svc.Status(ctx, 3)
	require.NoError(t, err)
	require.Zero(t, status.SignedCount, "the first partial week still resets on Monday")
	exec(`INSERT INTO check_in_activity_usage_daily (user_id, business_date, ordinary_spent)
		VALUES (1, '2026-12-06', 100.00000001), (1, '2026-12-07', 900)`)
	var wg sync.WaitGroup
	type result struct {
		status CheckInStatus
		err    error
	}
	results := make(chan result, 8)
	for range cap(results) {
		wg.Go(func() { status, err := svc.Sign(ctx, 1); results <- result{status, err} })
	}
	wg.Wait()
	close(results)
	var firstAward int64
	for res := range results {
		require.NoError(t, res.err)
		require.Equal(t, 1, res.status.SignedCount)
		require.Equal(t, []string{"2026-12-07"}, res.status.SignedDates)
		require.EqualValues(t, 500, res.status.TodayIncentiveCents, "Monday sign-in uses Sunday spend, even without a Sunday sign-in")
		require.Zero(t, res.status.EstimatedIncentiveCents)
		require.Equal(t, "paid", res.status.TodayIncentiveStatus)
		if firstAward == 0 {
			firstAward = res.status.TodayFixedCents
		}
		require.Equal(t, firstAward, res.status.TodayFixedCents)
	}
	require.Positive(t, firstAward)
	fixed, err := grants.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_fixed", SourceNo: "1:2026-12-07"})
	require.NoError(t, err)
	require.EqualValues(t, 1, fixed.Total, "concurrent sign calls grant once")
	require.Equal(t, checkInDollars(firstAward).String(), fixed.Items[0].Amount)
	require.Equal(t, ActivityBalanceTypeOrdinary, fixed.Items[0].BalanceType)
	require.Nil(t, fixed.Items[0].ExpiresAt, "main-balance rewards do not expire")
	state, err = svc.Config(ctx)
	require.NoError(t, err)
	require.True(t, state.BudgetAlert)
	firstPage, err := svc.Rewards(ctx, 1, 1, 1)
	require.NoError(t, err)
	require.EqualValues(t, 2, firstPage.Total)
	require.Equal(t, "fixed", firstPage.Items[0].Kind)
	require.Empty(t, firstPage.Items[0].SpendDate)
	require.Empty(t, firstPage.Items[0].UserEmail)
	version := firstPage.Items[0].ConfigVersion
	adminPage, err := svc.RewardsFiltered(ctx, CheckInRewardFilter{IncludeUserEmail: true, PageSize: 1})
	require.NoError(t, err)
	require.Greater(t, adminPage.Total, firstPage.Total)
	require.Len(t, adminPage.Items, 1)
	require.Equal(t, "first@example.test", adminPage.Items[0].UserEmail)
	monday, err := svc.RewardsFiltered(ctx, CheckInRewardFilter{IncludeUserEmail: true, UserEmail: "FIRST@EXAMPLE.TEST", Page: 2, PageSize: 1})
	require.NoError(t, err)
	require.EqualValues(t, 2, monday.Total)
	require.Len(t, monday.Items, 1)
	require.Equal(t, "first@example.test", monday.Items[0].UserEmail)
	require.Equal(t, "2026-12-06", monday.Items[0].SpendDate)
	require.EqualValues(t, 10000, monday.Items[0].SpendCents)
	require.True(t, now.Equal(*monday.Items[0].PaidAt))

	now = dateAt(9) // Tuesday missed: Wednesday receives slot 2, not slot 3.
	exec(`INSERT INTO check_in_activity_usage_daily (user_id, business_date, ordinary_spent)
		VALUES (1, '2026-12-08', 120), (1, '2026-12-09', 150), (2, '2026-12-09', 100)`)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	var originalAmounts pq.Int64Array
	require.NoError(t, db.QueryRow(`SELECT amounts_cents FROM check_in_activity_weeks WHERE user_id = 1`).Scan(&originalAmounts))
	require.Equal(t, originalAmounts[1], status.TodayFixedCents)
	require.Equal(t, []string{"2026-12-07", "2026-12-09"}, status.SignedDates)
	require.NoError(t, svc.SettleDue(ctx))

	cfg.RebateBPS = 1000
	state, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, cfg, state.Current)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 500, status.RebateBPS, "today's completed sign-in retains its rule")
	require.EqualValues(t, 600, status.TodayIncentiveCents, "do not recalculate an already-paid amount")
	status, err = svc.Status(ctx, 2)
	require.NoError(t, err)
	require.True(t, status.CanSign)
	require.EqualValues(t, 1000, status.RebateBPS, "an unsigned user sees the new rebate on the same day")
	state, err = svc.SetEnabled(ctx, false)
	require.NoError(t, err)
	require.False(t, state.Enabled)
	now = dateAt(10)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "disabled", status.Reason)
	_, err = svc.Sign(ctx, 1)
	require.Error(t, err, "pausing blocks new sign-ins")
	state, err = svc.SetEnabled(ctx, true)
	require.NoError(t, err)
	require.True(t, state.Enabled)
	require.Equal(t, cfg, state.Current)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	var amounts pq.Int64Array
	require.NoError(t, db.QueryRow(`SELECT amounts_cents FROM check_in_activity_weeks WHERE user_id = 1 AND week_start = '2026-12-07'`).Scan(&amounts))
	require.Equal(t, originalAmounts, amounts, "changing only the rebate must not redraw fixed awards")
	require.Equal(t, originalAmounts[2], status.TodayFixedCents)
	require.EqualValues(t, 1000, status.RebateBPS)
	require.EqualValues(t, 1500, status.TodayIncentiveCents, "new rule applies at sign-in to yesterday's spend")
	require.Equal(t, []string{"2026-12-07", "2026-12-09", "2026-12-10"}, status.SignedDates)

	cfg.WeeklyRewardCents, cfg.MinRewardCents, cfg.MaxRewardCents, cfg.CreditValidDays = 700, 100, 100, 3
	_, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	status, err = svc.Sign(ctx, 1) // Same day is idempotent even after changing fixed rewards.
	require.NoError(t, err)
	require.Equal(t, originalAmounts[2], status.TodayFixedCents)
	require.Equal(t, 3, status.SignedCount)
	status, err = svc.Sign(ctx, 2)
	require.NoError(t, err)
	require.EqualValues(t, 100, status.TodayFixedCents, "a new sign-in on that day uses the new amount")
	require.Equal(t, "not_qualified", status.TodayIncentiveStatus, "exactly the threshold does not qualify")
	now = dateAt(11)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 100, status.TodayFixedCents)
	require.Equal(t, 4, status.SignedCount)
	var ordinal int
	var expiry *time.Time
	require.NoError(t, db.QueryRow(`SELECT s.ordinal, r.expires_at FROM check_in_activity_signs s
		JOIN check_in_activity_rewards r USING (user_id, business_date) WHERE s.user_id = 1 AND s.business_date = '2026-12-11' AND r.kind = 'fixed'`).Scan(&ordinal, &expiry))
	require.Equal(t, 4, ordinal)
	require.Nil(t, expiry, "fixed rewards now stay in the main balance without expiry")
	require.NoError(t, db.QueryRow(`SELECT amounts_cents FROM check_in_activity_weeks WHERE user_id = 1 AND week_start = '2026-12-07'`).Scan(&amounts))
	require.Equal(t, originalAmounts[:3], amounts[:3], "used slots are not redrawn")
	require.Equal(t, pq.Int64Array{100, 100, 100, 100}, amounts[3:])

	now = dateAt(13)
	exec(`INSERT INTO check_in_activity_usage_daily (user_id, business_date, ordinary_spent)
		VALUES (1, '2026-12-12', 120), (2, '2026-12-12', 100), (3, '2026-12-13', 120)`)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1200, status.TodayIncentiveCents)
	_, err = svc.Sign(ctx, 2)
	require.NoError(t, err)
	var sundayVersion int64
	require.NoError(t, db.QueryRow(`SELECT config_version FROM check_in_activity_signs WHERE user_id = 1 AND business_date = '2026-12-13'`).Scan(&sundayVersion))
	require.NotEqual(t, version, sundayVersion)
	cfg.Audience, cfg.RebateBPS, cfg.CreditValidDays = "recharged", 2000, 5
	state, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	require.Equal(t, cfg, state.Current)
	status, err = svc.Status(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, "ineligible", status.Reason, "audience changes apply on the same day")
	state, err = svc.SetEnabled(ctx, false)
	require.NoError(t, err)
	require.False(t, state.Enabled)
	require.Equal(t, "recharged", state.Current.Audience)
	require.EqualValues(t, 2000, state.Current.RebateBPS)
	status, err = svc.Status(ctx, 3)
	require.NoError(t, err)
	require.False(t, status.Available)

	now = dateAt(14)
	require.NoError(t, svc.SettleDue(ctx)) // New rewards were already final when the user signed.
	page, err := svc.RewardsFiltered(ctx, CheckInRewardFilter{Date: "2026-12-13", Kind: "incentive", Status: "paid"})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, "2026-12-12", page.Items[0].SpendDate)
	require.EqualValues(t, 12000, page.Items[0].SpendCents)
	require.EqualValues(t, 1200, page.Items[0].AmountCents)
	require.Equal(t, sundayVersion, page.Items[0].ConfigVersion)
	require.True(t, dateAt(13).Equal(*page.Items[0].PaidAt))
	require.Nil(t, page.Items[0].ExpiresAt, "main-balance rewards have no expiry")
	page, err = svc.RewardsFiltered(ctx, CheckInRewardFilter{UserID: 2, Kind: "incentive", Date: "2026-12-13"})
	require.NoError(t, err)
	require.Equal(t, "not_qualified", page.Items[0].Status)
	incentive, err := grants.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_incentive", SourceNo: "1:2026-12-13"})
	require.NoError(t, err)
	require.EqualValues(t, 1, incentive.Total, "the legacy worker must not pay a new reward again")
	require.Equal(t, "12", incentive.Items[0].Amount)
	notQualified, err := grants.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_incentive", UserID: 2})
	require.NoError(t, err)
	require.Empty(t, notQualified.Items)

	state, err = svc.SetEnabled(ctx, true)
	require.NoError(t, err)
	require.Equal(t, cfg, state.Current)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.Available)
	require.Equal(t, "ineligible", status.Reason)
	require.Zero(t, status.SignedCount)
	require.Equal(t, "2026-12-14", status.WeekStart)
	exec(`INSERT INTO payment_orders (user_id, order_type, amount, status, expires_at, completed_at, refund_at, refund_amount, pay_amount)
		VALUES (1, 'balance', 99, 'REFUNDED', NOW(), NOW(), NOW(), 99, 99), (2, 'subscription', 50, 'COMPLETED', NOW(), NOW(), NULL, 0, 50),
		(3, 'balance', 50, 'REFUND_REQUESTED', NOW(), NOW(), NULL, 50, 50)`)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.False(t, status.CanSign)
	status, err = svc.Status(ctx, 2)
	require.NoError(t, err)
	require.False(t, status.CanSign)
	var before string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id = 3`).Scan(&before))
	status, err = svc.Sign(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, 1, status.SignedCount)
	require.EqualValues(t, 2000, status.RebateBPS)
	require.EqualValues(t, 2400, status.TodayIncentiveCents)
	awarded := status.TodayFixedCents + status.TodayIncentiveCents
	var after string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id = 3`).Scan(&after))
	require.Equal(t, checkInDollars(awarded).String(), decimal.RequireFromString(after).Sub(decimal.RequireFromString(before)).String(),
		"the sign-in credited exactly its rewards to the main balance")
	now = dateAt(14).AddDate(0, 0, 5)
	status, err = svc.Status(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, decimal.RequireFromString(after).Shift(2).Floor().IntPart(), status.CreditAvailableCents,
		"main-balance rewards never expire")
}

func TestCheckInPostgresDailySpendMinimum(t *testing.T) {
	ctx, db := newCheckInPostgresTestDB(t)
	applyCheckInTestMigrations(t, ctx, db, "254_activity_balance_grants.sql", "255_check_in_immediate_activation.sql", "256_check_in_live_rules.sql", "257_check_in_prior_day_rebate.sql", "258_check_in_rewards_to_main_balance.sql")
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	svc := NewCheckInActivityService(db)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, timezone.Location())
	svc.clock = func(context.Context, *sql.Tx) (time.Time, error) { return now, nil }
	cfg := defaultCheckInConfig()
	cfg.Enabled = true
	_, err := svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	exec(`UPDATE check_in_activity_configs SET rules = rules - 'min_daily_spend_cents'`)
	status, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.CanSign, "old rule snapshots without the new field have no minimum")
	require.Zero(t, status.MinDailySpendCents)

	cfg.MinDailySpendCents = 250
	state, err := svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	require.EqualValues(t, 250, state.Current.MinDailySpendCents)
	exec(`INSERT INTO check_in_activity_usage_daily (user_id, business_date, ordinary_spent)
		VALUES (1, '2026-12-06', 120), (1, '2026-12-07', 2.49999999)`)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.Available)
	require.False(t, status.CanSign)
	require.Equal(t, "insufficient_spend", status.Reason)
	require.EqualValues(t, 249, status.TodaySpendCents, "display must not round up to the threshold")
	_, err = svc.Sign(ctx, 1)
	require.Equal(t, http.StatusForbidden, infraerrors.Code(err))
	require.Equal(t, "CHECK_IN_INSUFFICIENT_SPEND", infraerrors.Reason(err))
	rewards, err := svc.Rewards(ctx, 1, 1, 20)
	require.NoError(t, err)
	require.Zero(t, rewards.Total, "a blocked attempt must not pay even if yesterday qualified")

	exec(`UPDATE check_in_activity_usage_daily SET ordinary_spent = 2.50 WHERE user_id = 1 AND business_date = '2026-12-07'`)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.CanSign, "the exact minimum qualifies")
	require.EqualValues(t, 250, status.TodaySpendCents)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.SignedToday)
	require.Positive(t, status.TodayFixedCents)
	require.EqualValues(t, 600, status.TodayIncentiveCents, "the rebate is still 5% of yesterday's $120, not today's $2.50")

	cfg.MinDailySpendCents = 500
	_, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.SignedToday, "saving a higher minimum must not undo a completed check-in")
	require.EqualValues(t, 1, status.SignedCount)
	require.EqualValues(t, 250, status.MinDailySpendCents)

	now = now.AddDate(0, 0, 1)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.False(t, status.CanSign)
	require.Zero(t, status.TodaySpendCents, "spending progress resets on the next platform day")
	require.EqualValues(t, 500, status.MinDailySpendCents)
	cfg.MinDailySpendCents = 0
	_, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	status, err = svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.SignedToday, "saving zero removes the requirement immediately")
}

func TestCheckInPostgresPriorDayLegacyDedupAndRetry(t *testing.T) {
	ctx, db := newCheckInPostgresTestDB(t)
	applyCheckInTestMigrations(t, ctx, db, "254_activity_balance_grants.sql", "255_check_in_immediate_activation.sql", "256_check_in_live_rules.sql", "258_check_in_rewards_to_main_balance.sql")
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	// Rewards now credit the main balance, so failures are injected there.
	exec(`CREATE TABLE test_fail_balance (enabled boolean);
		INSERT INTO test_fail_balance VALUES (false);
		CREATE FUNCTION test_fail_balance_update() RETURNS TRIGGER LANGUAGE plpgsql AS $$
		BEGIN
			IF (SELECT enabled FROM test_fail_balance) THEN
				RAISE EXCEPTION 'simulated balance credit failure';
			END IF;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER test_fail_balance_trigger BEFORE UPDATE OF balance ON users
			FOR EACH ROW EXECUTE FUNCTION test_fail_balance_update();`)
	failBalance := func(enabled bool) { exec(`UPDATE test_fail_balance SET enabled = $1`, enabled) }
	now := time.Date(2026, 12, 13, 11, 25, 0, 0, timezone.Location())
	svc := NewCheckInActivityService(db)
	svc.clock = func(context.Context, *sql.Tx) (time.Time, error) { return now, nil }
	cfg := defaultCheckInConfig()
	cfg.Enabled = true
	_, err := svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	var version int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT active_config_version FROM check_in_activity_control`).Scan(&version))
	// Simulate claims already written by the old binary, before spend_date exists.
	exec(`INSERT INTO check_in_activity_weeks (user_id, week_start, config_version, amounts_cents, signed_count)
		SELECT id, '2026-12-07', $1, ARRAY[70,70,70,70,70,75,75]::bigint[], 1 FROM users WHERE id IN (1,2)`, version)
	exec(`INSERT INTO check_in_activity_signs (user_id, business_date, week_start, ordinal, config_version, signed_at)
		SELECT id, '2026-12-13', '2026-12-07', 1, $1, $2 FROM users WHERE id IN (1,2)`, version, now)
	exec(`INSERT INTO check_in_activity_rewards (user_id, business_date, kind, status, config_version)
		SELECT id, '2026-12-13', 'incentive', 'pending', $1 FROM users WHERE id IN (1,2)`, version)
	exec(`INSERT INTO check_in_activity_usage_daily (user_id, business_date, ordinary_spent)
		VALUES (1, '2026-12-13', 120), (2, '2026-12-13', 100), (3, '2026-12-13', 200)`)
	applyCheckInTestMigrations(t, ctx, db, "257_check_in_prior_day_rebate.sql", "258_check_in_rewards_to_main_balance.sql")
	cfg.RebateBPS, cfg.CreditValidDays = 2000, 3
	_, err = svc.SaveConfig(ctx, cfg)
	require.NoError(t, err)
	legacyToday, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.EqualValues(t, 600, legacyToday.EstimatedIncentiveCents, "legacy pending preview retains the version at sign-in")

	now = now.AddDate(0, 0, 1)
	status, err := svc.Sign(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.SignedToday)
	require.Positive(t, status.TodayFixedCents)
	require.Empty(t, status.TodayIncentiveStatus, "a pending legacy claim already owns the spend date")
	_, err = db.ExecContext(ctx, `INSERT INTO check_in_activity_rewards (user_id, business_date, spend_date, kind, status, config_version)
		VALUES (1, '2026-12-14', '2026-12-13', 'incentive', 'not_qualified', $1)`, version)
	var uniqueErr *pq.Error
	require.ErrorAs(t, err, &uniqueErr)
	require.Equal(t, "check_in_activity_incentive_spend_date_uidx", uniqueErr.Constraint)

	grants := NewActivityBalanceGrantService(db)
	failBalance(true)
	_, err = svc.Sign(ctx, 3)
	require.Error(t, err)
	status, err = svc.Status(ctx, 3)
	require.NoError(t, err)
	require.False(t, status.SignedToday, "a failed balance credit rolls back the sign-in")
	fixed, err := grants.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_fixed", UserID: 3})
	require.NoError(t, err)
	require.Zero(t, fixed.Total, "a failed credit also rolls back the fixed reward receipt")
	failBalance(false)
	status, err = svc.Sign(ctx, 3)
	require.NoError(t, err)
	require.Equal(t, 1, status.SignedCount)
	require.EqualValues(t, 4000, status.TodayIncentiveCents)

	_, err = svc.SetEnabled(ctx, false)
	require.NoError(t, err)
	failBalance(true)
	require.Error(t, svc.SettleDue(ctx))
	retry, err := svc.RewardsFiltered(ctx, CheckInRewardFilter{UserID: 1, Kind: "incentive", Status: "retry"})
	require.NoError(t, err)
	require.EqualValues(t, 1, retry.Total)
	require.Equal(t, "2026-12-13", retry.Items[0].SpendDate)
	failBalance(false)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range cap(results) {
		wg.Go(func() { results <- svc.SettleDue(ctx) })
	}
	wg.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	legacy, err := svc.RewardsFiltered(ctx, CheckInRewardFilter{UserID: 1, Kind: "incentive"})
	require.NoError(t, err)
	require.EqualValues(t, 1, legacy.Total, "Monday's sign-in must not duplicate the legacy Sunday claim")
	require.Equal(t, "paid", legacy.Items[0].Status)
	require.Equal(t, "2026-12-13", legacy.Items[0].SpendDate)
	require.EqualValues(t, 600, legacy.Items[0].AmountCents)
	require.Equal(t, version, legacy.Items[0].ConfigVersion)
	require.True(t, now.Equal(*legacy.Items[0].PaidAt))
	require.Nil(t, legacy.Items[0].ExpiresAt, "settled legacy incentives now land in the main balance")
	paid, err := grants.List(ctx, ActivityBalanceGrantFilter{Cause: "check_in_incentive", UserID: 1})
	require.NoError(t, err)
	require.EqualValues(t, 1, paid.Total, "multiple legacy settlement attempts grant once")
	_, err = svc.SetEnabled(ctx, true)
	require.NoError(t, err)
	status, err = svc.Sign(ctx, 2)
	require.NoError(t, err)
	require.Empty(t, status.TodayIncentiveStatus, "a previously ineligible legacy claim must not reopen")
}
func TestCheckInPostgresLegacyActivation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		enabled       bool
		firstPending  bool
		dates         string
		pendingRebate int64
		preferCurrent bool
	}{
		{"pending first activation with legacy future start", true, true, `{"start_date":"2099-01-01"}`, 1710, true},
		{"identical rules with legacy past end while paused", false, false, `{"end_date":"2000-01-01"}`, 500, true},
		{"different pending rules on an existing activity", true, false, `{"end_date":"2000-01-01"}`, 1710, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, db := newCheckInPostgresTestDB(t)
			applyCheckInTestMigrations(t, ctx, db, "254_activity_balance_grants.sql")
			var today string
			require.NoError(t, db.QueryRowContext(ctx, `SELECT to_char(CURRENT_DATE, 'YYYY-MM-DD')`).Scan(&today))
			now, err := parseCheckInDate(today)
			require.NoError(t, err)
			weekStart := checkInWeekStart(now)
			monday := weekStart.Format(checkInDateLayout)
			nextMonday := weekStart.AddDate(0, 0, checkInDaysInWeek).Format(checkInDateLayout)
			activationDate := nextMonday

			cfg := defaultCheckInConfig()
			original, err := json.Marshal(cfg)
			require.NoError(t, err)
			if !tc.firstPending {
				activationDate = monday
				_, err = db.ExecContext(ctx, `INSERT INTO check_in_activity_configs (effective_date, rules) VALUES ($1::date, $2::jsonb)`, monday, string(original))
				require.NoError(t, err)
			}
			cfg.RebateBPS = tc.pendingRebate
			latest, err := json.Marshal(cfg)
			require.NoError(t, err)
			_, err = db.ExecContext(ctx, `INSERT INTO check_in_activity_configs (effective_date, rules)
				VALUES ($1::date, $2::jsonb), ($1::date, $3::jsonb || $4::jsonb)`, nextMonday, string(original), string(latest), tc.dates)
			require.NoError(t, err)
			_, err = db.ExecContext(ctx, `UPDATE check_in_activity_control SET enabled = $1, first_effective_date = $2::date WHERE id = 1`, tc.enabled, activationDate)
			require.NoError(t, err)
			applyCheckInTestMigrations(t, ctx, db, "255_check_in_immediate_activation.sql")

			wantDate := nextMonday
			if tc.preferCurrent {
				wantDate = monday
			}
			var wantVersion int64
			require.NoError(t, db.QueryRowContext(ctx, `SELECT max(id) FROM check_in_activity_configs WHERE effective_date = $1::date`, wantDate).Scan(&wantVersion))
			applyCheckInTestMigrations(t, ctx, db, "256_check_in_live_rules.sql", "257_check_in_prior_day_rebate.sql", "258_check_in_rewards_to_main_balance.sql")
			var activeVersion int64
			require.NoError(t, db.QueryRowContext(ctx, `SELECT active_config_version FROM check_in_activity_control`).Scan(&activeVersion))
			require.Equal(t, wantVersion, activeVersion)

			svc := NewCheckInActivityService(db)
			svc.clock = func(context.Context, *sql.Tx) (time.Time, error) { return now, nil }
			state, err := svc.Config(ctx)
			require.NoError(t, err)
			require.Equal(t, tc.enabled, state.Enabled, "upgrading must not toggle the switch")
			require.Equal(t, cfg.RebateBPS, state.Current.RebateBPS)
			raw, err := json.Marshal(state)
			require.NoError(t, err)
			for _, obsolete := range []string{`"start_date"`, `"end_date"`, `"scheduled"`, `"effective_date"`} {
				require.NotContains(t, string(raw), obsolete)
			}

			if !tc.enabled {
				_, err = svc.Sign(ctx, 1)
				require.Error(t, err)
				state, err = svc.SetEnabled(ctx, true)
				require.NoError(t, err)
				require.True(t, state.Enabled)
			}
			status, err := svc.Sign(ctx, 1)
			require.NoError(t, err, "legacy activity dates must not gate the current day")
			require.Equal(t, []string{today}, status.SignedDates)
			require.Equal(t, cfg.RebateBPS, status.RebateBPS)
			var signedVersion int64
			require.NoError(t, db.QueryRowContext(ctx, `SELECT config_version FROM check_in_activity_signs WHERE user_id = 1`).Scan(&signedVersion))
			require.Equal(t, activeVersion, signedVersion)
		})
	}
}
