package billing

import (
	"errors"
	"fmt"
)

var (
	ErrPlanNotFound           = errors.New("billing plan not found")
	ErrInvalidEntitlement     = errors.New("invalid entitlement")
	ErrSubscriptionMissing    = errors.New("billing subscription not found")
	ErrInvalidSyncState       = errors.New("invalid billing sync state")
	ErrUnknownProviderStatus  = errors.New("unknown billing provider status")
	ErrCustomerConflict       = errors.New("billing customer does not match")
	ErrSubscriptionConflict   = errors.New("billing subscription does not match")
)

// ErrLimitReached is returned when current+requested exceeds a finite cap.
type ErrLimitReached struct {
	Feature Feature
	Limit   int64
	Current int64
}

func (e *ErrLimitReached) Error() string {
	if e == nil {
		return "plan limit reached"
	}
	return fmt.Sprintf("plan limit reached: feature=%s current=%d limit=%d", e.Feature, e.Current, e.Limit)
}

func LimitReached(feature Feature, limit, current int64) error {
	return &ErrLimitReached{Feature: feature, Limit: limit, Current: current}
}
