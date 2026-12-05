package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const checkInInsufficientSpend = "insufficient_spend"

type CheckInStatus struct {
	Available               bool      `json:"available"`
	CanSign                 bool      `json:"can_sign"`
	SignedToday             bool      `json:"signed_today"`
	Date                    string    `json:"date"`
	WeekStart               string    `json:"week_start"`
	NextResetAt             time.Time `json:"next_reset_at"`
	NextDayAt               time.Time `json:"next_day_at"`
	SignedCount             int       `json:"signed_count"`
	SignedDates             []string  `json:"signed_dates"`
	TodaySpendCents         int64     `json:"today_spend_cents"`
	TodayFixedCents         int64     `json:"today_fixed_cents"`
	TodayIncentiveCents     int64     `json:"today_incentive_cents"`
	EstimatedIncentiveCents int64     `json:"estimated_incentive_cents"` // Legacy pending/retry rows only.
	FixedEnabled            bool      `json:"fixed_enabled"`
	IncentiveEnabled        bool      `json:"incentive_enabled"`
	WeeklyRewardCents       int64     `json:"weekly_reward_cents"`
	MinDailySpendCents      int64     `json:"min_daily_spend_cents"`
	ThresholdCents          int64     `json:"threshold_cents"`
	RebateBPS               int64     `json:"rebate_bps"`
	CreditAvailableCents    int64     `json:"credit_available_cents"`
	// disabled, ineligible, insufficient_spend or already_signed; empty when signable.
	Reason               string `json:"reason,omitempty"`
	TodayIncentiveStatus string `json:"today_incentive_status,omitempty"`
}

func (s *CheckInActivityService) Status(ctx context.Context, userID int64) (CheckInStatus, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return CheckInStatus{}, err
	}
	defer tx.Rollback()
	accountStatus, err := checkInAccountStatus(ctx, tx, userID, false)
	if err != nil {
		return CheckInStatus{}, err
	}
	control, err := readCheckInControl(ctx, tx, "")
	if err != nil {
		return CheckInStatus{}, err
	}
	now, err := s.now(ctx, tx)
	if err != nil {
		return CheckInStatus{}, err
	}
	status, _, err := readCheckInStatus(ctx, tx, userID, accountStatus, control, now)
	if err != nil {
		return CheckInStatus{}, err
	}
	return status, tx.Commit()
}

func checkInAccountStatus(ctx context.Context, tx *sql.Tx, userID int64, lock bool) (string, error) {
	query := `SELECT status FROM users WHERE id = $1 AND deleted_at IS NULL`
	if lock {
		query += ` FOR UPDATE`
	}
	var status string
	err := tx.QueryRowContext(ctx, query, userID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", infraerrors.NotFound("CHECK_IN_USER_NOT_FOUND", "user does not exist")
	}
	return status, err
}

func readCheckInStatus(ctx context.Context, tx *sql.Tx, userID int64, accountStatus string, control checkInControl, now time.Time) (CheckInStatus, checkInRule, error) {
	week := checkInWeekStart(now)
	status := CheckInStatus{
		Date: now.Format(checkInDateLayout), WeekStart: week.Format(checkInDateLayout),
		NextResetAt: week.AddDate(0, 0, checkInDaysInWeek), NextDayAt: now.AddDate(0, 0, 1),
		SignedDates: []string{},
	}
	status.NextDayAt = time.Date(status.NextDayAt.Year(), status.NextDayAt.Month(), status.NextDayAt.Day(), 0, 0, 0, 0, now.Location())
	rule, err := checkInRuleByVersion(ctx, tx, control.version)
	if err != nil {
		return CheckInStatus{}, rule, err
	}
	cfg := rule.config

	rows, err := tx.QueryContext(ctx, `SELECT to_char(business_date, 'YYYY-MM-DD'), config_version FROM check_in_activity_signs
		WHERE user_id = $1 AND week_start = $2::date ORDER BY business_date`, userID, status.WeekStart)
	if err != nil {
		return CheckInStatus{}, rule, err
	}
	defer rows.Close()
	var signedVersion int64
	for rows.Next() {
		var date string
		var version int64
		if err := rows.Scan(&date, &version); err != nil {
			return CheckInStatus{}, rule, err
		}
		status.SignedDates = append(status.SignedDates, date)
		if date == status.Date {
			status.SignedToday = true
			signedVersion = version
		}
	}
	if err := rows.Err(); err != nil {
		return CheckInStatus{}, rule, err
	}
	status.SignedCount = len(status.SignedDates)

	// Once signed, both the displayed rules and estimate for today must match
	// the earned reward, even if an admin has saved new rules since then.
	rewardConfig := cfg
	if signedVersion != 0 && signedVersion != rule.version {
		signedRule, err := checkInRuleByVersion(ctx, tx, signedVersion)
		if err != nil {
			return CheckInStatus{}, rule, err
		}
		rewardConfig = signedRule.config
	}
	status.FixedEnabled, status.IncentiveEnabled = rewardConfig.FixedEnabled, rewardConfig.IncentiveEnabled
	status.WeeklyRewardCents, status.ThresholdCents, status.RebateBPS = rewardConfig.WeeklyRewardCents, rewardConfig.ThresholdCents, rewardConfig.RebateBPS
	status.MinDailySpendCents = rewardConfig.MinDailySpendCents

	var spend, balance decimal.Decimal
	err = tx.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT ordinary_spent FROM check_in_activity_usage_daily WHERE user_id = $1 AND business_date = $2::date), 0),
		COALESCE((SELECT balance FROM users WHERE id = $1), 0),
		COALESCE((SELECT amount_cents FROM check_in_activity_rewards WHERE user_id = $1 AND business_date = $2::date AND kind = 'fixed'), 0),
		COALESCE(incentive.status, ''), COALESCE(incentive.amount_cents, 0)
		FROM (SELECT 1) AS account
		LEFT JOIN check_in_activity_rewards incentive ON incentive.user_id = $1 AND incentive.business_date = $2::date AND incentive.kind = 'incentive'`,
		userID, status.Date).Scan(&spend, &balance, &status.TodayFixedCents, &status.TodayIncentiveStatus, &status.TodayIncentiveCents)
	if err != nil {
		return CheckInStatus{}, rule, err
	}
	// Round progress down so it never shows the minimum as reached before the actual spend qualifies.
	status.TodaySpendCents = spend.Shift(2).Floor().IntPart()
	// The reward lands in the ordinary balance, so show that spendable amount.
	status.CreditAvailableCents = decimal.Max(balance, decimal.Zero).Shift(2).Floor().IntPart()
	if status.TodayIncentiveStatus == "pending" || status.TodayIncentiveStatus == "retry" {
		status.EstimatedIncentiveCents = checkInRebateCents(spend, rewardConfig)
	}

	switch {
	case !control.enabled || rule.version == 0 || !cfg.hasRewards():
		status.Reason = "disabled"
	default:
		status.Available = true
		eligible := accountStatus == domain.StatusActive
		if eligible && cfg.Audience == "recharged" && !status.SignedToday {
			// A refund request sets refund_amount before any actual refund; use the
			// recorded refund time and completed recharge, not a requested amount.
			err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payment_orders
				WHERE user_id = $1 AND order_type = 'balance' AND completed_at IS NOT NULL
				AND status <> 'REFUNDED' AND (refund_at IS NULL OR refund_amount < amount))`, userID).Scan(&eligible)
			if err != nil {
				return CheckInStatus{}, rule, err
			}
		}
		switch {
		case status.SignedToday:
			status.Reason = "already_signed"
		case !eligible:
			status.Reason = "ineligible"
		case spend.LessThan(checkInDollars(cfg.MinDailySpendCents)):
			status.Reason = checkInInsufficientSpend
		default:
			status.CanSign = true
		}
	}
	return status, rule, nil
}

func (s *CheckInActivityService) Sign(ctx context.Context, userID int64) (CheckInStatus, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckInStatus{}, err
	}
	defer tx.Rollback()
	accountStatus, err := checkInAccountStatus(ctx, tx, userID, true)
	if err != nil {
		return CheckInStatus{}, err
	}
	control, err := readCheckInControl(ctx, tx, " FOR SHARE")
	if err != nil {
		return CheckInStatus{}, err
	}
	now, err := s.now(ctx, tx)
	if err != nil {
		return CheckInStatus{}, err
	}
	status, rule, err := readCheckInStatus(ctx, tx, userID, accountStatus, control, now)
	if err != nil {
		return CheckInStatus{}, err
	}
	if status.SignedToday {
		return status, tx.Commit()
	}
	if !status.CanSign {
		if status.Reason == checkInInsufficientSpend {
			return CheckInStatus{}, infraerrors.Forbidden("CHECK_IN_INSUFFICIENT_SPEND", "today's eligible spending is below the check-in minimum")
		}
		return CheckInStatus{}, infraerrors.Forbidden("CHECK_IN_UNAVAILABLE", "check-in is unavailable: "+status.Reason)
	}

	amounts, count, err := checkInWeeklyAmounts(ctx, tx, userID, status.WeekStart, rule)
	if err != nil {
		return CheckInStatus{}, err
	}
	version := rule.version
	_, err = tx.ExecContext(ctx, `INSERT INTO check_in_activity_signs (user_id, business_date, week_start, ordinal, config_version, signed_at)
		VALUES ($1, $2::date, $3::date, $4, $5, $6)`, userID, status.Date, status.WeekStart, count+1, version, now)
	if err != nil {
		return CheckInStatus{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE check_in_activity_weeks SET signed_count = signed_count + 1,
		amounts_cents = $3, config_version = $4 WHERE user_id = $1 AND week_start = $2::date`, userID, status.WeekStart, amounts, version)
	if err != nil {
		return CheckInStatus{}, err
	}
	if rule.config.FixedEnabled {
		amount := amounts[count]
		if err := grantCheckInReward(ctx, tx, userID, status.Date, "fixed", amount, now); err != nil {
			return CheckInStatus{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO check_in_activity_rewards
			(user_id, business_date, kind, status, amount_cents, paid_at, config_version)
			VALUES ($1, $2::date, 'fixed', 'paid', $3, $4, $5)`, userID, status.Date, amount, now, version)
		if err != nil {
			return CheckInStatus{}, err
		}
	}
	if rule.config.IncentiveEnabled {
		if err := settlePreviousCheckInSpend(ctx, tx, userID, now, rule); err != nil {
			return CheckInStatus{}, err
		}
	}
	status, _, err = readCheckInStatus(ctx, tx, userID, accountStatus, control, now)
	if err != nil {
		return CheckInStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return CheckInStatus{}, err
	}
	if s.onBalanceCredited != nil && status.TodayFixedCents+status.TodayIncentiveCents > 0 {
		s.onBalanceCredited(ctx, userID)
	}
	return status, nil
}

// The user row lock serializes changes to this allocation. New fixed rules
// resize the unused rewards according to the new bounds without resetting the
// ordinal or touching any signs, rewards, or credits already issued.
func checkInWeeklyAmounts(ctx context.Context, tx *sql.Tx, userID int64, weekStart string, rule checkInRule) (pq.Int64Array, int, error) {
	var amounts pq.Int64Array
	var version int64
	var count int
	err := tx.QueryRowContext(ctx, `SELECT amounts_cents, signed_count, config_version FROM check_in_activity_weeks
		WHERE user_id = $1 AND week_start = $2::date`, userID, weekStart).Scan(&amounts, &count, &version)
	newWeek := errors.Is(err, sql.ErrNoRows)
	if !newWeek && err != nil {
		return nil, 0, err
	}
	needsAllocation := newWeek
	if !newWeek {
		if len(amounts) != checkInDaysInWeek || count < 0 || count >= checkInDaysInWeek {
			return nil, 0, fmt.Errorf("inconsistent check-in allocation for user %d and week %s", userID, weekStart)
		}
		if version != rule.version {
			previous, err := checkInRuleByVersion(ctx, tx, version)
			if err != nil {
				return nil, 0, err
			}
			needsAllocation = !rule.config.sameFixedRule(previous.config)
		}
	}
	if needsAllocation {
		var allocation [checkInDaysInWeek]int64
		if rule.config.FixedEnabled {
			allocation, err = checkInAllocate(rule.config, checkInRandomBelow)
			if err != nil {
				return nil, 0, err
			}
		}
		// Keep the used slots as they were; only the remaining suffix follows the new rule.
		copy(allocation[:count], amounts)
		amounts = pq.Int64Array(allocation[:])
	}
	if newWeek {
		_, err := tx.ExecContext(ctx, `INSERT INTO check_in_activity_weeks (user_id, week_start, config_version, amounts_cents)
			VALUES ($1, $2::date, $3, $4)`, userID, weekStart, rule.version, amounts)
		if err != nil {
			return nil, 0, err
		}
	}
	return amounts, count, nil
}

// grantCheckInReward credits the user's ordinary balance. Its immutable receipt
// makes a replay idempotent even if the caller retries after a partial failure.
func grantCheckInReward(ctx context.Context, tx *sql.Tx, userID int64, businessDate, kind string, cents int64, grantedAt time.Time) error {
	in := ActivityBalanceGrantInput{
		UserID: userID, Cause: "check_in_" + kind, SourceNo: fmt.Sprintf("%d:%s", userID, businessDate),
		Amount: checkInDollars(cents), BalanceType: ActivityBalanceTypeOrdinary, GrantedAt: grantedAt,
	}
	return GrantActivityBalance(ctx, tx, in, func(ctx context.Context, tx *sql.Tx, grant ActivityBalanceGrantInput) error {
		_, err := tx.ExecContext(ctx, `UPDATE users SET balance = balance + $1, updated_at = NOW() WHERE id = $2`,
			grant.Amount.String(), grant.UserID)
		return err
	})
}
