package unit_test

import (
	"testing"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/service"
)

func TestPayCycleStart_UsesLagosMonth(t *testing.T) {
	// 23:30 UTC on the last day of January is already 00:30 on 1 February in
	// Lagos, so the cycle must be February.
	tm := time.Date(2026, 1, 31, 23, 30, 0, 0, time.UTC)
	got := service.PayCycleStart(tm)
	if got.Format("2006-01-02") != "2026-02-01" {
		t.Fatalf("expected 2026-02-01 cycle start, got %s", got.Format("2006-01-02"))
	}
}

func TestNextSalaryDate(t *testing.T) {
	now := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC) // 13:00 Lagos, 10 Feb

	cases := []struct {
		name string
		day  int
		want string
	}{
		{"later this month", 28, "2026-02-28"},
		{"already passed, rolls to next month", 5, "2026-03-05"},
		{"clamps to end of February", 31, "2026-02-28"},
		{"today counts as upcoming", 10, "2026-02-10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := service.NextSalaryDate(now, tc.day).Format("2006-01-02"); got != tc.want {
				t.Fatalf("want %s, got %s", tc.want, got)
			}
		})
	}
}

func TestNextSalaryDate_WrapsYear(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	if got := service.NextSalaryDate(now, 2).Format("2006-01-02"); got != "2027-01-02" {
		t.Fatalf("expected 2027-01-02, got %s", got)
	}
}

func TestDaysUntil(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	target := time.Date(2026, 3, 4, 1, 0, 0, 0, time.UTC) // Lagos 02:00
	if got := service.DaysUntil(now, target); got != 3 {
		t.Fatalf("expected 3 days, got %d", got)
	}
	if got := service.DaysUntil(now, now.AddDate(0, 0, -1)); got != -1 {
		t.Fatalf("expected -1 day, got %d", got)
	}
}
