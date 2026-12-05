package service

import (
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/shopspring/decimal"
)

func TestCheckInAllocationBoundsAndExactSum(t *testing.T) {
	for _, total := range []int64{65 * 7, 65*7 + 1, 500, 78*7 - 1, 78 * 7} {
		cfg := defaultCheckInConfig()
		cfg.WeeklyRewardCents = total
		for seed := int64(0); seed < 200; seed++ {
			rng := rand.New(rand.NewSource(seed))
			amounts, err := checkInAllocate(cfg, func(n int64) (int64, error) { return rng.Int63n(n), nil })
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for _, cents := range amounts {
				if cents < cfg.MinRewardCents || cents > cfg.MaxRewardCents {
					t.Fatalf("seed %d produced invalid slot %d: %v", seed, cents, amounts)
				}
				sum += cents
			}
			if sum != total {
				t.Fatalf("total %d, seed %d: %v sums to %d", total, seed, amounts, sum)
			}
		}
	}
}

func TestCheckInRebateUsesExactStrictThresholdAndHalfUpRounding(t *testing.T) {
	cfg := defaultCheckInConfig()
	for _, tt := range []struct {
		spend string
		cents int64
	}{
		{"-1", 0}, {"99.99999999", 0}, {"100.00", 0}, {"100.00000001", 500},
		{"100.01", 500}, {"100.09999999", 500}, {"100.10", 501}, {"120", 600},
	} {
		if got := checkInRebateCents(decimal.RequireFromString(tt.spend), cfg); got != tt.cents {
			t.Errorf("spend %s: got %d cents, want %d", tt.spend, got, tt.cents)
		}
	}
}

func TestCheckInSimulationUsesSignOrdinalAndPriorDaySpend(t *testing.T) {
	seed := int64(-12)
	input := CheckInSimulationInput{
		Config: defaultCheckInConfig(), Seed: &seed, WeekStart: "2026-12-28",
		Days: []CheckInSimulationDayInput{{Signed: true, SpendCents: 10_000}, {SpendCents: 15_000}, {Signed: true, SpendCents: 12_000}, {}, {}, {}, {Signed: true, SpendCents: 10_001}},
	}
	a, err := SimulateCheckIn(input)
	if err != nil {
		t.Fatal(err)
	}
	b, err := SimulateCheckIn(input)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("seeded preview not reproducible: %v / %v / %v", a, b, err)
	}
	if a.Days[0].Ordinal != 1 || a.Days[0].SpendDate != "2026-12-27" || a.Days[0].IncentiveCents != 0 || a.Days[1].Ordinal != 0 || a.Days[1].IncentiveCents != 0 ||
		a.Days[2].Ordinal != 2 || a.Days[2].FixedCents != a.AmountsCents[1] || a.Days[2].IncentiveCents != 600 ||
		a.Days[6].Ordinal != 3 || a.Days[6].SpendDate != "2027-01-02" || a.Days[6].PayoutDate != "2027-01-03" || a.IncentiveTotalCents != 1100 ||
		a.FixedTotalCents != a.AmountsCents[0]+a.AmountsCents[1]+a.AmountsCents[2] {
		t.Fatalf("unexpected simulation: %+v", a)
	}
	for i := range input.Days {
		input.Days[i].Signed = true
	}
	full, err := SimulateCheckIn(input)
	if err != nil || full.FixedTotalCents != 500 {
		t.Fatalf("full week %+v: %v", full, err)
	}
}

func TestCheckInSimulationGatesTodayButRebatesYesterday(t *testing.T) {
	cfg := defaultCheckInConfig()
	cfg.MinDailySpendCents = 250
	input := CheckInSimulationInput{Config: cfg, Days: make([]CheckInSimulationDayInput, 7)}
	input.Days[0] = CheckInSimulationDayInput{Signed: true, SpendCents: 12_000, TodaySpendCents: 249}
	input.Days[1] = CheckInSimulationDayInput{Signed: true, SpendCents: 11_000, TodaySpendCents: 250}
	input.Days[2] = CheckInSimulationDayInput{Signed: true, SpendCents: 0, TodaySpendCents: 251}
	sim, err := SimulateCheckIn(input)
	if err != nil {
		t.Fatal(err)
	}
	if day := sim.Days[0]; !day.SpendBlocked || day.Signed || day.Ordinal != 0 || day.FixedCents != 0 || day.IncentiveCents != 0 {
		t.Fatalf("below minimum unexpectedly awarded: %+v", day)
	}
	if day := sim.Days[1]; day.SpendBlocked || !day.Signed || day.Ordinal != 1 || day.IncentiveCents != 550 {
		t.Fatalf("at the minimum, yesterday's spend should determine the rebate: %+v", day)
	}
	if day := sim.Days[2]; !day.Signed || day.Ordinal != 2 || day.IncentiveCents != 0 {
		t.Fatalf("a sign-in may qualify without a rebate: %+v", day)
	}
}

func TestCheckInCalendarAndConfigValidation(t *testing.T) {
	loc := timezone.Location()
	sunday := time.Date(2027, 1, 3, 23, 59, 59, 0, loc)
	if got := checkInWeekStart(sunday.UTC()).Format(checkInDateLayout); got != "2026-12-28" {
		t.Fatal(got)
	}
	if got := checkInWeekStart(sunday.Add(time.Second).UTC()).Format(checkInDateLayout); got != "2027-01-04" {
		t.Fatal(got)
	}
	for _, change := range []func(*CheckInConfig){
		func(c *CheckInConfig) { c.Audience = "unsupported" },
		func(c *CheckInConfig) { c.MinRewardCents = 0 },
		func(c *CheckInConfig) { c.WeeklyRewardCents = 454 },
		func(c *CheckInConfig) { c.WeeklyRewardCents = 547 },
		func(c *CheckInConfig) { c.ThresholdCents = -1 },
		func(c *CheckInConfig) { c.MinDailySpendCents = -1 },
		func(c *CheckInConfig) { c.MinDailySpendCents = checkInMaxCents + 1 },
		func(c *CheckInConfig) { c.RebateBPS = 0 },
		func(c *CheckInConfig) { c.RebateBPS = 10_001 },
		func(c *CheckInConfig) { c.CreditValidDays = 0 },
		func(c *CheckInConfig) { c.Enabled, c.FixedEnabled, c.IncentiveEnabled = true, false, false },
	} {
		cfg := defaultCheckInConfig()
		change(&cfg)
		if err := validateCheckInConfig(cfg); err == nil {
			t.Errorf("accepted invalid config: %+v", cfg)
		}
	}
}
