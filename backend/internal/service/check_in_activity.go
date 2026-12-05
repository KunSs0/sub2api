package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

// CheckInActivityService shares the users row lock with usage billing. A writer
// must take that lock before assigning a business date and touching that user's ledger.
type CheckInActivityService struct {
	db    *sql.DB
	clock func(context.Context, *sql.Tx) (time.Time, error) // nil uses the database clock
	// onBalanceCredited drops a cached balance after new rewards are committed.
	// A stale lower balance would otherwise gate spending until the cache expires.
	onBalanceCredited func(context.Context, int64)
}

func NewCheckInActivityService(db *sql.DB) *CheckInActivityService {
	return &CheckInActivityService{db: db}
}

func (s *CheckInActivityService) now(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var now time.Time
	var err error
	if s.clock != nil {
		now, err = s.clock(ctx, tx)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now)
	}
	return now.In(timezone.Location()), err
}

type checkInControl struct {
	enabled bool
	version int64
}

func readCheckInControl(ctx context.Context, tx *sql.Tx, lock string) (checkInControl, error) {
	var control checkInControl
	err := tx.QueryRowContext(ctx, `SELECT enabled, COALESCE(active_config_version, 0)
		FROM check_in_activity_control WHERE id = 1`+lock).Scan(&control.enabled, &control.version)
	return control, err
}

type checkInRule struct {
	version int64
	config  CheckInConfig
}

type checkInRow interface{ Scan(...any) error }

func readCheckInRule(row checkInRow) (checkInRule, error) {
	var rule checkInRule
	var raw []byte
	err := row.Scan(&rule.version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return checkInRule{config: defaultCheckInConfig()}, nil
	}
	if err != nil {
		return rule, err
	}
	if err = json.Unmarshal(raw, &rule.config); err != nil {
		return rule, fmt.Errorf("decode check-in rule version %d: %w", rule.version, err)
	}
	return rule, nil
}

func checkInRuleByVersion(ctx context.Context, tx *sql.Tx, version int64) (checkInRule, error) {
	if version == 0 {
		return checkInRule{config: defaultCheckInConfig()}, nil
	}
	return readCheckInRule(tx.QueryRowContext(ctx, `SELECT id, rules FROM check_in_activity_configs WHERE id = $1`, version))
}

func (s *CheckInActivityService) Config(ctx context.Context) (CheckInConfigState, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return CheckInConfigState{}, err
	}
	defer tx.Rollback()
	control, err := readCheckInControl(ctx, tx, "")
	if err != nil {
		return CheckInConfigState{}, err
	}
	now, err := s.now(ctx, tx)
	if err != nil {
		return CheckInConfigState{}, err
	}
	state, err := checkInConfigState(ctx, tx, control, now)
	if err != nil {
		return CheckInConfigState{}, err
	}
	return state, tx.Commit()
}

func checkInConfigState(ctx context.Context, tx *sql.Tx, control checkInControl, now time.Time) (CheckInConfigState, error) {
	rule, err := checkInRuleByVersion(ctx, tx, control.version)
	if err != nil {
		return CheckInConfigState{}, err
	}
	rule.config.Enabled = control.enabled
	state := CheckInConfigState{Enabled: control.enabled, Current: rule.config}
	if rule.config.BudgetAlertCents > 0 {
		week := checkInWeekStart(now)
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents), 0) >= $1::bigint
			FROM check_in_activity_rewards WHERE status = 'paid' AND business_date >= $2::date AND business_date < $3::date`,
			rule.config.BudgetAlertCents, week.Format(checkInDateLayout), week.AddDate(0, 0, checkInDaysInWeek).Format(checkInDateLayout)).Scan(&state.BudgetAlert)
	}
	return state, err
}

func (s *CheckInActivityService) SaveConfig(ctx context.Context, cfg CheckInConfig) (CheckInConfigState, error) {
	if err := validateCheckInConfig(cfg); err != nil {
		return CheckInConfigState{}, err
	}
	return s.saveCheckInConfig(ctx, cfg.Enabled, &cfg)
}

// SetEnabled changes only the operational switch, except for initializing default rules on a fresh install.
func (s *CheckInActivityService) SetEnabled(ctx context.Context, enabled bool) (CheckInConfigState, error) {
	return s.saveCheckInConfig(ctx, enabled, nil)
}

func (s *CheckInActivityService) saveCheckInConfig(ctx context.Context, enabled bool, draft *CheckInConfig) (CheckInConfigState, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CheckInConfigState{}, err
	}
	defer tx.Rollback()
	control, err := readCheckInControl(ctx, tx, " FOR UPDATE")
	if err != nil {
		return CheckInConfigState{}, err
	}
	now, err := s.now(ctx, tx)
	if err != nil {
		return CheckInConfigState{}, err
	}
	current, err := checkInRuleByVersion(ctx, tx, control.version)
	if err != nil {
		return CheckInConfigState{}, err
	}
	cfg := current.config
	if draft != nil {
		cfg = *draft
	} else if enabled {
		cfg.Enabled = true
		if err := validateCheckInConfig(cfg); err != nil {
			return CheckInConfigState{}, err
		}
	}

	// New sign-ins share this control lock, so none can observe a switch or
	// version halfway through a save. Do not modify an existing rule snapshot.
	cfg.Enabled, current.config.Enabled = false, false
	version := control.version
	if cfg != current.config || (enabled && version == 0) {
		version, err = insertCheckInRule(ctx, tx, checkInWeekStart(now).Format(checkInDateLayout), cfg)
		if err != nil {
			return CheckInConfigState{}, err
		}
	}
	if enabled != control.enabled || version != control.version {
		// first_effective_date is retained solely as the billing activation marker.
		if _, err := tx.ExecContext(ctx, `UPDATE check_in_activity_control SET enabled = $1,
			active_config_version = NULLIF($2::bigint, 0),
			first_effective_date = CASE WHEN $1 THEN COALESCE(first_effective_date, $3::date) ELSE first_effective_date END WHERE id = 1`,
			enabled, version, now.Format(checkInDateLayout)); err != nil {
			return CheckInConfigState{}, err
		}
		control = checkInControl{enabled: enabled, version: version}
	}
	state, err := checkInConfigState(ctx, tx, control, now)
	if err != nil {
		return CheckInConfigState{}, err
	}
	return state, tx.Commit()
}

// The legacy Monday column remains for historical and rollback compatibility.
// The active pointer, not this date, controls when the rules apply.
func insertCheckInRule(ctx context.Context, tx *sql.Tx, weekStart string, cfg CheckInConfig) (int64, error) {
	payload, err := json.Marshal(cfg)
	if err != nil {
		return 0, err
	}
	var version int64
	err = tx.QueryRowContext(ctx, `INSERT INTO check_in_activity_configs (effective_date, rules) VALUES ($1::date, $2::jsonb) RETURNING id`,
		weekStart, string(payload)).Scan(&version)
	return version, err
}
