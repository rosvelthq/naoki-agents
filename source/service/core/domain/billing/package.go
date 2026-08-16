package billing

import "fmt"

// Interval is the catalog billing period.
type Interval string

const (
	IntervalMonth Interval = "month"
	IntervalYear  Interval = "year"
)

func (i Interval) IsValid() bool {
	return i == IntervalMonth || i == IntervalYear
}

func (i Interval) String() string { return string(i) }

// BillingMode is how quantity is charged.
type BillingMode string

const (
	BillingModeFlat    BillingMode = "flat"
	BillingModePerSeat BillingMode = "per_seat"
)

func (m BillingMode) IsValid() bool {
	return m == BillingModeFlat || m == BillingModePerSeat
}

func (m BillingMode) String() string { return string(m) }

// Package is a catalog row (physical table bil_plans). Behavior is the six limits.
type Package struct {
	ID              string
	Code            string
	Interval        Interval
	BillingMode     BillingMode
	Name            string
	Description     string
	ProductRID      string
	PriceRID        string
	UnitAmountCents int
	Currency        string
	Limits          Limits
	IsPublic        bool
	Active          bool
	Sort            int
}

const DefaultPlanCode = "free"

func (p Package) Validate() error {
	if p.Code == "" {
		return fmt.Errorf("%w: package code is required", ErrInvalidEntitlement)
	}
	if !p.Interval.IsValid() {
		return fmt.Errorf("%w: invalid interval %q", ErrInvalidEntitlement, p.Interval)
	}
	if !p.BillingMode.IsValid() {
		return fmt.Errorf("%w: invalid billing mode %q", ErrInvalidEntitlement, p.BillingMode)
	}
	if p.UnitAmountCents < 0 {
		return fmt.Errorf("%w: unit amount must be non-negative", ErrInvalidEntitlement)
	}
	return nil
}

// IsPaidCheckoutTarget reports whether Checkout may sell this package.
func (p Package) IsPaidCheckoutTarget() bool {
	return p.Active && p.IsPublic && p.PriceRID != "" && p.Code != DefaultPlanCode
}
