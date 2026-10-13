// Package llmspendlimit defines organization monthly LLM spend caps.
package llmspendlimit

import (
	"errors"
	"fmt"
	"time"
)

var ErrInvalid = errors.New("invalid monthly LLM limit")

// MaxMonthlyCredits is the largest credit cap in major units; its scaled
// value (millionths) still fits in an int64.
const MaxMonthlyCredits = 1_000_000_000_000

// Limit holds optional monthly caps. Nil means that dimension is unlimited;
// zero is deliberately a valid cap and blocks new turns.
type Limit struct {
	OrganizationID           string
	MonthlyTokenLimit        *int64
	MonthlyCreditLimitScaled *int64
	UpdatedAt                time.Time
	UpdatedBy                string
}

func (l Limit) Validate() error {
	if l.MonthlyTokenLimit != nil && *l.MonthlyTokenLimit < 0 {
		return ErrInvalid
	}
	if l.MonthlyCreditLimitScaled != nil && *l.MonthlyCreditLimitScaled < 0 {
		return ErrInvalid
	}
	return nil
}

// Period returns the current UTC calendar month as a half-open interval.
func Period(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// ErrMonthlyLimitReached is returned before a provider call when completed
// usage has reached a configured dimension cap.
type ErrMonthlyLimitReached struct {
	Dimension   string
	Limit       int64
	Current     int64
	PeriodStart time.Time
	PeriodEnd   time.Time
}

func (e *ErrMonthlyLimitReached) Error() string {
	return fmt.Sprintf("monthly LLM %s limit reached (%d/%d)", e.Dimension, e.Current, e.Limit)
}

// Check reports the first reached cap. Equality intentionally blocks.
func Check(limit Limit, tokens, creditsScaled int64, now time.Time) error {
	start, end := Period(now)
	if limit.MonthlyTokenLimit != nil && tokens >= *limit.MonthlyTokenLimit {
		return &ErrMonthlyLimitReached{Dimension: "tokens", Limit: *limit.MonthlyTokenLimit, Current: tokens, PeriodStart: start, PeriodEnd: end}
	}
	if limit.MonthlyCreditLimitScaled != nil && creditsScaled >= *limit.MonthlyCreditLimitScaled {
		return &ErrMonthlyLimitReached{Dimension: "credits", Limit: *limit.MonthlyCreditLimitScaled, Current: creditsScaled, PeriodStart: start, PeriodEnd: end}
	}
	return nil
}
