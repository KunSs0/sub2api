package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// CHECK_IN_BILLING_POSTGRES_BIN=/usr/lib/postgresql/14/bin go test ./internal/repository -run TestCheckInBilling_Postgres
// The test always starts its own Unix-socket-only server; no external DSN is accepted.
func TestCheckInBilling_Postgres(t *testing.T) {
	bin := os.Getenv("CHECK_IN_BILLING_POSTGRES_BIN")
	if bin == "" {
		t.Skip("set CHECK_IN_BILLING_POSTGRES_BIN to run on disposable PostgreSQL")
	}
	if os.Getuid() == 0 {
		t.Skip("initdb requires an unprivileged user")
	}
	ctx := context.Background()
	dir, err := os.MkdirTemp("/tmp", "checkin-billing-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	data := filepath.Join(dir, "data")
	run := func(exe string, args ...string) {
		out, err := exec.CommandContext(ctx, filepath.Join(bin, exe), args...).CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	run("initdb", "-D", data, "--no-locale", "--auth-local=trust", "--auth-host=reject", "--username=checkin_billing_test")
	run("pg_ctl", "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", fmt.Sprintf("-k %s -h ''", dir), "-w", "start")
	t.Cleanup(func() { run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop") })
	db, err := sql.Open("postgres", "host="+dir+" dbname=postgres user=checkin_billing_test sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	execSQL := func(query string, args ...any) {
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	readFloat := func(query string, args ...any) float64 {
		var v float64
		require.NoError(t, db.QueryRowContext(ctx, query, args...).Scan(&v))
		return v
	}
	execSQL(`CREATE TABLE users (id BIGINT PRIMARY KEY, balance NUMERIC(20,8) NOT NULL,
		frozen_balance NUMERIC(20,8) NOT NULL DEFAULT 0, total_recharged NUMERIC(20,8) NOT NULL DEFAULT 0,
		updated_at timestamptz, deleted_at timestamptz)`)
	for _, migration := range []string{"071_add_usage_billing_dedup.sql", "073_add_usage_billing_dedup_archive.sql", "253_check_in_activity.sql"} {
		contents, err := os.ReadFile(filepath.Join("..", "..", "migrations", migration))
		require.NoError(t, err)
		execSQL(string(contents))
	}
	r := &usageBillingRepository{db: db}
	ur := newUserRepositoryWithSQL(nil, db)
	grant := func(userID int64, offsetDay int, amount int, expiryHours int) {
		execSQL(`INSERT INTO check_in_activity_credits (user_id,business_date,kind,amount,remaining,granted_at,expires_at)
			VALUES ($1,CURRENT_DATE + $2::integer,'fixed',$3,$3,clock_timestamp()-interval '2 day',clock_timestamp()+$4::integer * interval '1 hour')`, userID, offsetDay, amount, expiryHours)
	}
	debit := func(userID int64, key string, cost float64) *service.UsageBillingCommand {
		return &service.UsageBillingCommand{UserID: userID, APIKeyID: 7, RequestID: key, BalanceCost: cost}
	}
	checkSplit := func(key string, credit, cash, overdraft float64) {
		var a, b, c float64
		require.NoError(t, db.QueryRowContext(ctx, `SELECT activity_spent,ordinary_spent,overdraft FROM check_in_activity_billing_debits WHERE request_id=$1`, key).Scan(&a, &b, &c))
		require.Equal(t, []float64{credit, cash, overdraft}, []float64{a, b, c})
	}
	t.Run("credits first and no duplicate ordinary or overdraft attribution", func(t *testing.T) {
		execSQL(`INSERT INTO users (id,balance,total_recharged) VALUES (1,3,9)`)
		execSQL(`UPDATE check_in_activity_control SET enabled = true`)
		grant(1, 0, 70, -1)
		grant(1, 1, 2, 1)
		grant(1, 2, 5, 2)
		available, err := ur.GetAPIUsageSpendableBalance(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, 10.0, available)
		single := debit(1, "single", 3)
		result, err := r.Apply(ctx, single)
		require.NoError(t, err)
		require.Zero(t, *result.CashCharged)
		require.Equal(t, 3.0, *result.NewBalance)
		require.Zero(t, readFloat(`SELECT remaining FROM check_in_activity_credits WHERE user_id=1 AND business_date=CURRENT_DATE+1`))
		require.Equal(t, 4.0, readFloat(`SELECT remaining FROM check_in_activity_credits WHERE user_id=1 AND business_date=CURRENT_DATE+2`))
		outcomes, err := r.ApplyBatch(ctx, []*service.UsageBillingCommand{single, debit(1, "batch-mixed", 6), debit(1, "batch-debt", 4)})
		require.NoError(t, err)
		require.False(t, outcomes[0].Result.Applied)
		require.Equal(t, 1.0, *outcomes[1].Result.NewBalance)
		require.True(t, outcomes[2].Result.BalanceOverdrafted)
		checkSplit("single", 3, 0, 0)
		checkSplit("batch-mixed", 4, 2, 0)
		checkSplit("batch-debt", 0, 1, 3)
		require.Equal(t, 3.0, readFloat(`SELECT ordinary_spent FROM check_in_activity_usage_daily WHERE user_id=1`))
		require.Equal(t, 9.0, readFloat(`SELECT total_recharged FROM users WHERE id=1`))
		available, err = ur.GetAPIUsageSpendableBalance(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, -3.0, available)
	})
	t.Run("disabled credits remain usable and pending interest still accrues", func(t *testing.T) {
		execSQL(`INSERT INTO users (id,balance) VALUES (2,0)`)
		execSQL(`UPDATE check_in_activity_control SET enabled = false, first_effective_date = CURRENT_DATE`)
		grant(2, 0, 2, 1)
		r2, err := r.Apply(ctx, debit(2, "credit-only", 1))
		require.NoError(t, err)
		require.Zero(t, *r2.NewBalance)
		checkSplit("credit-only", 1, 0, 0)
		execSQL(`UPDATE users SET balance=9 WHERE id=2`)
		execSQL(`INSERT INTO check_in_activity_configs (id,effective_date,rules) VALUES (1,date_trunc('week', CURRENT_DATE)::date,'{}');
			INSERT INTO check_in_activity_weeks VALUES (2,date_trunc('week', CURRENT_DATE)::date,1,'{1,1,1,1,1,1,1}',1);
			INSERT INTO check_in_activity_signs VALUES (2,CURRENT_DATE,date_trunc('week', CURRENT_DATE)::date,1,1,clock_timestamp());
			INSERT INTO check_in_activity_rewards (user_id,business_date,kind,status,config_version) VALUES (2,CURRENT_DATE,'incentive','pending',1)`)
		_, err = r.Apply(ctx, debit(2, "after-pause", 3))
		require.NoError(t, err)
		checkSplit("after-pause", 1, 2, 0)
		require.Equal(t, 2.0, readFloat(`SELECT ordinary_spent FROM check_in_activity_usage_daily WHERE user_id=2`))
	})
	t.Run("image capture only counts settled cash and release restores original grant", func(t *testing.T) {
		execSQL(`INSERT INTO users (id,balance) VALUES (3,12)`)
		execSQL(`UPDATE check_in_activity_control SET enabled = true`)
		grant(3, 0, 3, 1)
		grant(3, 1, 2, 2)
		hold := &service.BatchImageBalanceHoldCommand{UserID: 3, APIKeyID: 7, BatchID: "job", RequestID: service.BatchImageHoldRequestID("job"), HoldAmount: 8}
		result, err := r.ReserveBatchImageBalance(ctx, hold)
		require.NoError(t, err)
		require.Equal(t, 9.0, *result.NewBalance)
		require.Equal(t, 3.0, *result.FrozenBalance)
		require.Zero(t, readFloat(`SELECT count(*) FROM check_in_activity_usage_daily WHERE user_id=3`))
		capture := &service.BatchImageBalanceHoldCommand{UserID: 3, APIKeyID: 7, BatchID: "job", RequestID: service.BatchImageCaptureRequestID("job"), HoldAmount: 8, ActualAmount: 6.5}
		result, err = r.CaptureBatchImageBalance(ctx, capture)
		require.NoError(t, err)
		require.Equal(t, 10.5, *result.NewBalance)
		require.Zero(t, *result.FrozenBalance)
		checkSplit(capture.RequestID, 5, 1.5, 0)
		result, err = r.CaptureBatchImageBalance(ctx, capture)
		require.NoError(t, err)
		require.False(t, result.Applied)
		require.Equal(t, 1.5, readFloat(`SELECT ordinary_spent FROM check_in_activity_usage_daily WHERE user_id=3`))
		_, err = r.ReleaseBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: 3, APIKeyID: 7, BatchID: "job", RequestID: service.BatchImageReleaseRequestID("job"), HoldAmount: 8})
		require.ErrorIs(t, err, service.ErrUsageBillingRequestConflict)
		grant(3, 2, 4, 3)
		_, err = r.ReserveBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: 3, APIKeyID: 7, BatchID: "job2", RequestID: service.BatchImageHoldRequestID("job2"), HoldAmount: 5})
		require.NoError(t, err)
		execSQL(`UPDATE check_in_activity_credits SET expires_at=clock_timestamp()-interval '1 second' WHERE user_id=3`)
		result, err = r.ReleaseBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: 3, APIKeyID: 7, BatchID: "job2", RequestID: service.BatchImageReleaseRequestID("job2"), HoldAmount: 5})
		require.NoError(t, err)
		require.Equal(t, 10.5, *result.NewBalance)
		require.Zero(t, *result.FrozenBalance)
		require.Equal(t, 4.0, readFloat(`SELECT remaining FROM check_in_activity_credits WHERE user_id=3 AND business_date=CURRENT_DATE+2`))
		available, err := ur.GetAPIUsageSpendableBalance(ctx, 3)
		require.NoError(t, err)
		require.Equal(t, 10.5, available)
	})
}
