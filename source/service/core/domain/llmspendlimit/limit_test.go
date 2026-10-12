package llmspendlimit

import (
	"errors"
	"testing"
	"time"
)

func ptr(v int64) *int64 { return &v }

func TestCheck_EqualityBlocksAndUsesUTCMonth(t *testing.T) {
	now := time.Date(2026, time.February, 1, 1, 2, 3, 0, time.FixedZone("west", -8*60*60))
	err := Check(Limit{MonthlyTokenLimit: ptr(10)}, 10, 0, now)
	var reached *ErrMonthlyLimitReached
	if !errors.As(err, &reached) || reached.Dimension != "tokens" || reached.PeriodStart != time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("err = %#v", err)
	}
}

func TestCheck_DimensionsAndDisabled(t *testing.T) {
	if err := Check(Limit{}, 999, 999, time.Now()); err != nil {
		t.Fatalf("disabled: %v", err)
	}
	err := Check(Limit{MonthlyCreditLimitScaled: ptr(5)}, 100, 5, time.Now())
	var reached *ErrMonthlyLimitReached
	if !errors.As(err, &reached) || reached.Dimension != "credits" {
		t.Fatalf("err = %#v", err)
	}
	if err := (Limit{MonthlyTokenLimit: ptr(-1)}).Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("validate = %v", err)
	}
}
