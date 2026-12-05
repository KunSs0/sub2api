package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

type CheckInReward struct {
	UserID        int64      `json:"user_id"`
	UserEmail     string     `json:"user_email,omitempty"`
	Date          string     `json:"date"`
	SpendDate     string     `json:"spend_date,omitempty"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	AmountCents   int64      `json:"amount_cents"`
	SpendCents    int64      `json:"spend_cents"`
	PaidAt        *time.Time `json:"paid_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
	ConfigVersion int64      `json:"config_version"`
}

type CheckInRewardPage struct {
	Items    []CheckInReward `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

type CheckInRewardFilter struct {
	UserID           int64
	UserEmail        string
	Kind             string
	Status           string
	Date             string
	Page             int
	PageSize         int
	IncludeUserEmail bool // Set only by the admin handler.
}

// Rewards lists all users only when called with userID == 0 (admin scope).
func (s *CheckInActivityService) Rewards(ctx context.Context, userID int64, page, pageSize int) (CheckInRewardPage, error) {
	return s.RewardsFiltered(ctx, CheckInRewardFilter{UserID: userID, Page: page, PageSize: pageSize})
}

func (s *CheckInActivityService) RewardsFiltered(ctx context.Context, f CheckInRewardFilter) (CheckInRewardPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	f.PageSize = min(f.PageSize, 100)
	badFilter := func(message string) error { return infraerrors.BadRequest("CHECK_IN_INVALID_REWARD_FILTER", message) }
	if f.UserID < 0 || int64(f.Page-1) > math.MaxInt64/int64(f.PageSize) {
		return CheckInRewardPage{}, badFilter("invalid user or page")
	}
	if f.Kind != "" && f.Kind != "fixed" && f.Kind != "incentive" {
		return CheckInRewardPage{}, badFilter("invalid reward kind")
	}
	switch f.Status {
	case "", "pending", "not_qualified", "paid", "retry":
	default:
		return CheckInRewardPage{}, badFilter("invalid reward status")
	}
	if f.Date != "" {
		if _, err := parseCheckInDate(f.Date); err != nil {
			return CheckInRewardPage{}, badFilter("invalid reward business date")
		}
	}
	var predicates []string
	var args []any
	bind := func(predicate string, v any) {
		args = append(args, v)
		predicates = append(predicates, fmt.Sprintf(predicate, len(args)))
	}
	if f.UserID > 0 {
		bind(`r.user_id = $%d`, f.UserID)
	}
	const joinUsers = ` LEFT JOIN users u ON u.id = r.user_id`
	countJoin := ""
	if f.UserEmail != "" {
		countJoin = joinUsers
		bind(`LOWER(u.email) = LOWER($%d)`, f.UserEmail)
	}
	if f.Kind != "" {
		bind(`r.kind = $%d`, f.Kind)
	}
	if f.Status != "" {
		bind(`r.status = $%d`, f.Status)
	}
	if f.Date != "" {
		bind(`r.business_date = $%d::date`, f.Date)
	}
	where := ""
	if len(predicates) > 0 {
		where = " WHERE " + strings.Join(predicates, " AND ")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return CheckInRewardPage{}, err
	}
	defer tx.Rollback()
	out := CheckInRewardPage{Page: f.Page, PageSize: f.PageSize, Items: []CheckInReward{}}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM check_in_activity_rewards r`+countJoin+where, args...).Scan(&out.Total); err != nil {
		return CheckInRewardPage{}, err
	}
	offset := int64(f.Page-1) * int64(f.PageSize)
	if offset >= out.Total {
		return out, tx.Commit()
	}
	pageClause := fmt.Sprintf(` ORDER BY r.business_date DESC, r.user_id DESC, r.kind LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, f.PageSize, offset)
	userEmail, userJoin := `''`, countJoin
	if f.IncludeUserEmail {
		userEmail = `COALESCE(u.email, '')`
		userJoin = joinUsers
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.user_id, to_char(r.business_date, 'YYYY-MM-DD'), r.kind, r.status, r.amount_cents,
		CASE WHEN r.kind = 'incentive' THEN to_char(COALESCE(r.spend_date, r.business_date), 'YYYY-MM-DD') ELSE '' END,
		CASE WHEN r.kind = 'fixed' OR r.status IN ('pending', 'retry') THEN COALESCE(d.ordinary_spent, 0) ELSE r.ordinary_spent END,
		r.paid_at, r.expires_at, r.config_version, `+userEmail+`
		FROM check_in_activity_rewards r LEFT JOIN check_in_activity_usage_daily d ON d.user_id = r.user_id AND d.business_date = COALESCE(r.spend_date, r.business_date)`+userJoin+where+pageClause, args...)
	if err != nil {
		return CheckInRewardPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var reward CheckInReward
		var spend decimal.Decimal
		if err = rows.Scan(&reward.UserID, &reward.Date, &reward.Kind, &reward.Status, &reward.AmountCents, &reward.SpendDate, &spend,
			&reward.PaidAt, &reward.ExpiresAt, &reward.ConfigVersion, &reward.UserEmail); err != nil {
			return CheckInRewardPage{}, err
		}
		reward.SpendCents = checkInDisplayCents(spend)
		out.Items = append(out.Items, reward)
	}
	if err = rows.Err(); err != nil {
		return CheckInRewardPage{}, err
	}
	return out, tx.Commit()
}

// settlePreviousCheckInSpend runs under the same user lock and transaction as
// Sign and billing. The credit belongs to today's sign-in; yesterday identifies
// the consumption uniquely, including a legacy claim for yesterday itself.
func settlePreviousCheckInSpend(ctx context.Context, tx *sql.Tx, userID int64, now time.Time, rule checkInRule) error {
	date := now.Format(checkInDateLayout)
	spendDate := now.AddDate(0, 0, -1).Format(checkInDateLayout)
	var spend decimal.Decimal
	err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT ordinary_spent FROM check_in_activity_usage_daily
		WHERE user_id = $1 AND business_date = $2::date), 0)
		WHERE NOT EXISTS (SELECT 1 FROM check_in_activity_rewards
			WHERE user_id = $1 AND kind = 'incentive' AND COALESCE(spend_date, business_date) = $2::date)`, userID, spendDate).Scan(&spend)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Keep the existing claim, including any pending legacy settlement.
	}
	if err != nil {
		return err
	}
	payment, err := payCheckInIncentive(ctx, tx, userID, date, spend, now, rule.config)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO check_in_activity_rewards
		(user_id, business_date, spend_date, kind, status, amount_cents, ordinary_spent, paid_at, expires_at, config_version)
		VALUES ($1, $2::date, $3::date, 'incentive', $4, $5, $6::numeric, $7, $8, $9)`,
		userID, date, spendDate, payment.status, payment.cents, spend.String(), payment.paidAt, payment.expiresAt, rule.version)
	return err
}

type checkInIncentivePayment struct {
	status    string
	cents     int64
	paidAt    *time.Time
	expiresAt *time.Time
}

func payCheckInIncentive(ctx context.Context, tx *sql.Tx, userID int64, date string, spend decimal.Decimal, now time.Time, cfg CheckInConfig) (checkInIncentivePayment, error) {
	cents := checkInRebateCents(spend, cfg)
	if cents == 0 {
		return checkInIncentivePayment{status: "not_qualified"}, nil
	}
	if cents > checkInMaxCents {
		return checkInIncentivePayment{}, fmt.Errorf("check-in incentive exceeds supported credit amount: %d cents", cents)
	}
	if err := grantCheckInReward(ctx, tx, userID, date, "incentive", cents, now); err != nil {
		return checkInIncentivePayment{}, err
	}
	// Main balance has no expiry; the reward history keeps the record only.
	return checkInIncentivePayment{status: "paid", cents: cents, paidAt: &now}, nil
}

const checkInDuePageSize = 200

type checkInDueReward struct {
	date   string
	userID int64
}

// SettleDue sweeps only legacy same-day claims for closed local business days.
// New incentives settle in Sign. A cursor lets later rewards proceed after
// a failure; the failed row is retried next run. Expiry is enforced at use by
// expires_at > the DB clock, so no destructive expiry sweep is necessary.
func (s *CheckInActivityService) SettleDue(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now, err := s.now(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	cutoff := now.Format(checkInDateLayout)
	cursor := checkInDueReward{date: "0001-01-01"}
	var firstErr error
	failures := 0
	for {
		due, err := s.checkInDuePage(ctx, cutoff, cursor)
		if err != nil {
			return errors.Join(firstErr, err)
		}
		for _, reward := range due {
			if err := ctx.Err(); err != nil {
				return errors.Join(firstErr, err)
			}
			if err := s.settleCheckInReward(ctx, reward); err != nil {
				// The payment transaction has rolled back. Don't overwrite a paid row
				// if another worker completed the same reward before this update.
				_, markErr := s.db.ExecContext(ctx, `UPDATE check_in_activity_rewards SET status = 'retry'
					WHERE user_id = $1 AND business_date = $2::date AND kind = 'incentive' AND spend_date IS NULL AND status = 'pending'`, reward.userID, reward.date)
				if firstErr == nil {
					firstErr = fmt.Errorf("settle check-in incentive for user %d on %s: %w", reward.userID, reward.date, errors.Join(err, markErr))
				}
				failures++
			}
			cursor = reward
		}
		if len(due) < checkInDuePageSize {
			break
		}
	}
	if firstErr != nil {
		return fmt.Errorf("%d check-in incentives failed: %w", failures, firstErr)
	}
	return nil
}

func (s *CheckInActivityService) checkInDuePage(ctx context.Context, cutoff string, cursor checkInDueReward) ([]checkInDueReward, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT to_char(business_date, 'YYYY-MM-DD'), user_id FROM check_in_activity_rewards
		WHERE kind = 'incentive' AND spend_date IS NULL AND status IN ('pending', 'retry')
		AND business_date < $1::date AND (business_date, user_id) > ($2::date, $3)
		ORDER BY business_date, user_id LIMIT $4`, cutoff, cursor.date, cursor.userID, checkInDuePageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := make([]checkInDueReward, 0, checkInDuePageSize)
	for rows.Next() {
		var reward checkInDueReward
		if err := rows.Scan(&reward.date, &reward.userID); err != nil {
			return nil, err
		}
		due = append(due, reward)
	}
	return due, rows.Err()
}

func (s *CheckInActivityService) settleCheckInReward(ctx context.Context, reward checkInDueReward) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Previously earned incentives also settle if an account is now disabled or
	// soft-deleted. A hard-deleted user has no reward rows (FK cascade).
	var userID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, reward.userID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now, err := s.now(ctx, tx)
	if err != nil || reward.date >= now.Format(checkInDateLayout) {
		return err
	}
	rule, err := readCheckInRule(tx.QueryRowContext(ctx, `SELECT c.id, c.rules
		FROM check_in_activity_rewards r JOIN check_in_activity_configs c ON c.id = r.config_version
		WHERE r.user_id = $1 AND r.business_date = $2::date AND r.kind = 'incentive' AND r.spend_date IS NULL AND r.status IN ('pending', 'retry')`, userID, reward.date))
	if err != nil || rule.version == 0 {
		return err // already handled by another worker, or the query failed
	}
	var spend decimal.Decimal
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT ordinary_spent FROM check_in_activity_usage_daily
		WHERE user_id = $1 AND business_date = $2::date), 0)`, userID, reward.date).Scan(&spend); err != nil {
		return err
	}
	payment, err := payCheckInIncentive(ctx, tx, userID, reward.date, spend, now, rule.config)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE check_in_activity_rewards SET status = $3, amount_cents = $4,
		ordinary_spent = $5::numeric, paid_at = $6, expires_at = NULL
		WHERE user_id = $1 AND business_date = $2::date AND kind = 'incentive'`,
		userID, reward.date, payment.status, payment.cents, spend.String(), payment.paidAt)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.onBalanceCredited != nil && payment.cents > 0 {
		s.onBalanceCredited(ctx, userID)
	}
	return nil
}
