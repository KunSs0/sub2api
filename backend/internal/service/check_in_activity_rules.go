package service

import (
	cryptorand "crypto/rand"
	"math/big"
	"math/rand"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/shopspring/decimal"
)

const (
	checkInDateLayout = "2006-01-02"
	checkInDaysInWeek = 7
	// Largest whole-cent amount representable by the NUMERIC(20,8) credit ledger.
	checkInMaxCents = 99_999_999_999_999
)

type CheckInConfig struct {
	Enabled            bool   `json:"enabled"`
	Audience           string `json:"audience"`
	MinDailySpendCents int64  `json:"min_daily_spend_cents"` // Zero leaves check-in unrestricted by spending.
	FixedEnabled       bool   `json:"fixed_enabled"`
	WeeklyRewardCents  int64  `json:"weekly_reward_cents"`
	MinRewardCents     int64  `json:"min_reward_cents"`
	MaxRewardCents     int64  `json:"max_reward_cents"`
	IncentiveEnabled   bool   `json:"incentive_enabled"`
	ThresholdCents     int64  `json:"threshold_cents"`
	RebateBPS          int64  `json:"rebate_bps"`
	CreditValidDays    int    `json:"credit_valid_days"`
	BudgetAlertCents   int64  `json:"budget_alert_cents"`
}

type CheckInConfigState struct {
	Enabled     bool          `json:"enabled"`
	Current     CheckInConfig `json:"current"`
	BudgetAlert bool          `json:"budget_alert,omitempty"`
}

type CheckInSimulationInput struct {
	Config    CheckInConfig               `json:"config"`
	Days      []CheckInSimulationDayInput `json:"days"`
	Seed      *int64                      `json:"seed,omitempty"`
	WeekStart string                      `json:"week_start,omitempty"`
}

type CheckInSimulationDayInput struct {
	Signed          bool  `json:"signed"`
	SpendCents      int64 `json:"spend_cents"`       // Previous business day's eligible spending for the rebate.
	TodaySpendCents int64 `json:"today_spend_cents"` // Spending on the check-in date for the sign-in minimum.
}

type CheckInSimulationDay struct {
	Signed         bool   `json:"signed"`
	SpendBlocked   bool   `json:"spend_blocked,omitempty"`
	Ordinal        int    `json:"ordinal"`
	SpendCents     int64  `json:"spend_cents"`
	SpendDate      string `json:"spend_date,omitempty"`
	FixedCents     int64  `json:"fixed_cents"`
	IncentiveCents int64  `json:"incentive_cents"`
	PayoutDate     string `json:"payout_date,omitempty"`
}

type CheckInSimulation struct {
	Days                []CheckInSimulationDay `json:"days"`
	WeekStart           string                 `json:"week_start,omitempty"`
	AmountsCents        []int64                `json:"amounts_cents"`
	FixedTotalCents     int64                  `json:"fixed_total_cents"`
	IncentiveTotalCents int64                  `json:"incentive_total_cents"`
}

func defaultCheckInConfig() CheckInConfig {
	return CheckInConfig{
		Audience: "all", FixedEnabled: true, WeeklyRewardCents: 500,
		MinRewardCents: 65, MaxRewardCents: 78, IncentiveEnabled: true,
		ThresholdCents: 10_000, RebateBPS: 500, CreditValidDays: 7,
	}
}

func checkInBadConfig(message string) error {
	return infraerrors.BadRequest("CHECK_IN_INVALID_CONFIG", message)
}

func (cfg CheckInConfig) hasRewards() bool {
	return cfg.FixedEnabled || cfg.IncentiveEnabled
}

func (cfg CheckInConfig) sameFixedRule(other CheckInConfig) bool {
	return cfg.FixedEnabled == other.FixedEnabled && (!cfg.FixedEnabled ||
		cfg.WeeklyRewardCents == other.WeeklyRewardCents && cfg.MinRewardCents == other.MinRewardCents && cfg.MaxRewardCents == other.MaxRewardCents)
}

func validateCheckInConfig(cfg CheckInConfig) error {
	if cfg.Audience != "all" && cfg.Audience != "recharged" {
		return checkInBadConfig("audience must be all or recharged")
	}
	if cfg.Enabled && !cfg.hasRewards() {
		return checkInBadConfig("at least one reward must be enabled")
	}
	for _, cents := range []int64{cfg.MinDailySpendCents, cfg.WeeklyRewardCents, cfg.MinRewardCents, cfg.MaxRewardCents, cfg.ThresholdCents, cfg.BudgetAlertCents} {
		if cents < 0 || cents > checkInMaxCents {
			return checkInBadConfig("money is outside the supported range")
		}
	}
	if cfg.FixedEnabled && (cfg.MinRewardCents <= 0 || cfg.MinRewardCents > cfg.MaxRewardCents ||
		cfg.WeeklyRewardCents < checkInDaysInWeek*cfg.MinRewardCents || cfg.WeeklyRewardCents > checkInDaysInWeek*cfg.MaxRewardCents) {
		return checkInBadConfig("weekly reward must fit seven positive awards within the configured bounds")
	}
	if cfg.RebateBPS < 0 || cfg.RebateBPS > 10_000 || (cfg.IncentiveEnabled && cfg.RebateBPS == 0) {
		return checkInBadConfig("an enabled rebate must be greater than 0 and at most 100 percent")
	}
	if cfg.CreditValidDays <= 0 || cfg.CreditValidDays > 36_500 {
		return checkInBadConfig("credit validity must be between 1 and 36500 days")
	}
	return nil
}

func parseCheckInDate(value string) (time.Time, error) {
	date, err := timezone.ParseInLocation(checkInDateLayout, value)
	if err != nil || date.Year() == 0 || date.Format(checkInDateLayout) != value {
		return time.Time{}, checkInBadConfig("date must be YYYY-MM-DD")
	}
	return date, nil
}

func checkInWeekStart(t time.Time) time.Time {
	return timezone.StartOfWeek(t.In(timezone.Location()))
}

// Simulation uses isolated randomness and doesn't inspect service state or real usage.
func SimulateCheckIn(input CheckInSimulationInput) (CheckInSimulation, error) {
	var out CheckInSimulation
	if err := validateCheckInConfig(input.Config); err != nil {
		return out, err
	}
	if len(input.Days) != checkInDaysInWeek {
		return out, infraerrors.BadRequest("CHECK_IN_INVALID_SIMULATION", "simulation requires seven days, starting on Monday")
	}
	var week time.Time
	if input.WeekStart != "" {
		var err error
		week, err = parseCheckInDate(input.WeekStart)
		if err != nil || week.Weekday() != time.Monday || week.AddDate(0, 0, -1).Year() < 1 || week.AddDate(0, 0, checkInDaysInWeek).Year() > 9999 {
			return out, infraerrors.BadRequest("CHECK_IN_INVALID_SIMULATION", "week_start must be a Monday in YYYY-MM-DD")
		}
	}
	for _, day := range input.Days {
		if day.SpendCents < 0 || day.SpendCents > checkInMaxCents || day.TodaySpendCents < 0 || day.TodaySpendCents > checkInMaxCents {
			return out, infraerrors.BadRequest("CHECK_IN_INVALID_SIMULATION", "spend is outside the supported range")
		}
	}
	out.WeekStart = input.WeekStart
	out.AmountsCents = []int64{}
	if input.Config.FixedEnabled {
		draw := checkInRandomBelow
		if input.Seed != nil {
			rng := rand.New(rand.NewSource(*input.Seed))
			draw = func(n int64) (int64, error) { return rng.Int63n(n), nil }
		}
		amounts, err := checkInAllocate(input.Config, draw)
		if err != nil {
			return CheckInSimulation{}, err
		}
		out.AmountsCents = amounts[:]
	}
	out.Days = make([]CheckInSimulationDay, len(input.Days))
	ordinal := 0
	for n, day := range input.Days {
		blocked := day.Signed && day.TodaySpendCents < input.Config.MinDailySpendCents
		result := CheckInSimulationDay{Signed: day.Signed && !blocked, SpendBlocked: blocked, SpendCents: day.SpendCents}
		if input.WeekStart != "" {
			result.SpendDate = week.AddDate(0, 0, n-1).Format(checkInDateLayout)
		}
		if result.Signed {
			ordinal++
			result.Ordinal = ordinal
			if input.Config.FixedEnabled {
				result.FixedCents = out.AmountsCents[ordinal-1]
			}
			result.IncentiveCents = checkInRebateCents(checkInDollars(day.SpendCents), input.Config)
			if result.IncentiveCents > 0 && input.WeekStart != "" {
				result.PayoutDate = week.AddDate(0, 0, n).Format(checkInDateLayout)
			}
			out.FixedTotalCents += result.FixedCents
			out.IncentiveTotalCents += result.IncentiveCents
		}
		out.Days[n] = result
	}
	return out, nil
}

func checkInRandomBelow(n int64) (int64, error) {
	value, err := cryptorand.Int(cryptorand.Reader, big.NewInt(n))
	if err != nil {
		return 0, err
	}
	return value.Int64(), nil
}

// Each draw leaves a feasible remainder for the unfilled slots. The shuffle
// avoids tying slots with a narrower feasible range to a particular sign day.
func checkInAllocate(cfg CheckInConfig, draw func(int64) (int64, error)) ([checkInDaysInWeek]int64, error) {
	var amounts [checkInDaysInWeek]int64
	remaining := cfg.WeeklyRewardCents
	for i := range amounts {
		left := int64(len(amounts) - i - 1)
		lo := cfg.MinRewardCents
		if feasibleMin := remaining - left*cfg.MaxRewardCents; feasibleMin > lo {
			lo = feasibleMin
		}
		hi := min(cfg.MaxRewardCents, remaining-left*cfg.MinRewardCents)
		amounts[i] = lo
		if hi > lo {
			delta, err := draw(hi - lo + 1)
			if err != nil {
				return amounts, err
			}
			amounts[i] += delta
		}
		remaining -= amounts[i]
	}
	for i := len(amounts) - 1; i > 0; i-- {
		j, err := draw(int64(i + 1))
		if err != nil {
			return amounts, err
		}
		amounts[i], amounts[j] = amounts[j], amounts[i]
	}
	return amounts, nil
}

func checkInDollars(cents int64) decimal.Decimal {
	return decimal.New(cents, -2)
}

func checkInRebateCents(spend decimal.Decimal, cfg CheckInConfig) int64 {
	if !cfg.IncentiveEnabled || spend.Cmp(checkInDollars(cfg.ThresholdCents)) <= 0 {
		return 0
	}
	// Spend is USD, BPS is 1/10000, and the result is cents: divide by 100.
	// Never round spend before the strict threshold comparison.
	return spend.Mul(decimal.NewFromInt(cfg.RebateBPS)).Shift(-2).Round(0).IntPart()
}

func checkInDisplayCents(spend decimal.Decimal) int64 {
	return spend.Shift(2).Round(0).IntPart()
}
