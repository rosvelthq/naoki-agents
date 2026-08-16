package billing

import (
	"fmt"
	"strings"
	"time"
)

// SubscriptionStatus is the local copy of the provider subscription status.
type SubscriptionStatus string

const (
	SubscriptionTrialing   SubscriptionStatus = "TRIALING"
	SubscriptionActive     SubscriptionStatus = "ACTIVE"
	SubscriptionPastDue    SubscriptionStatus = "PAST_DUE"
	SubscriptionIncomplete SubscriptionStatus = "INCOMPLETE"
	SubscriptionPaused     SubscriptionStatus = "PAUSED"
	SubscriptionCanceled   SubscriptionStatus = "CANCELED"
)

func (s SubscriptionStatus) IsValid() bool {
	switch s {
	case SubscriptionTrialing, SubscriptionActive, SubscriptionPastDue, SubscriptionIncomplete, SubscriptionPaused, SubscriptionCanceled:
		return true
	}
	return false
}

func (s SubscriptionStatus) String() string { return string(s) }

// IsPaidEffective reports whether entitlements use the subscribed paid package.
// Any other status falls back to Free.
func (s SubscriptionStatus) IsPaidEffective() bool {
	return s == SubscriptionActive || s == SubscriptionTrialing
}

// Subscription is the one local billing row per organization.
type Subscription struct {
	OrganizationID     string
	Package            Package
	CustomerRID        string
	SubscriptionRID    string
	Status             SubscriptionStatus
	Seats              int64
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
	ProviderCreatedAt  *time.Time
	SyncedAt           *time.Time
}

// EffectivePackage returns the subscribed package when status is paid-effective,
// otherwise the provided Free package.
func (s Subscription) EffectivePackage(free Package) Package {
	if s.Status.IsPaidEffective() {
		return s.Package
	}
	return free
}

// CheckoutState is the local write from checkout.session.completed.
type CheckoutState struct {
	EventRID        string
	OccurredAt      time.Time
	OrganizationID  string
	CustomerRID     string
	SubscriptionRID string
}

func (s CheckoutState) Validate() error {
	if strings.TrimSpace(s.EventRID) == "" || strings.TrimSpace(s.OrganizationID) == "" ||
		strings.TrimSpace(s.CustomerRID) == "" || strings.TrimSpace(s.SubscriptionRID) == "" ||
		s.OccurredAt.IsZero() {
		return fmt.Errorf("%w: checkout state is incomplete", ErrInvalidSyncState)
	}
	return nil
}

// ProviderSubscriptionState is the local write from a Stripe subscription event.
type ProviderSubscriptionState struct {
	EventRID           string
	OccurredAt         time.Time
	OrganizationID     string
	CustomerRID        string
	SubscriptionRID    string
	PriceRID           string
	Status             SubscriptionStatus
	Seats              int64
	CurrentPeriodStart time.Time
	CurrentPeriodEnd   time.Time
	CancelAtPeriodEnd  bool
	Deleted            bool
}

func (s ProviderSubscriptionState) Validate() error {
	if strings.TrimSpace(s.EventRID) == "" || strings.TrimSpace(s.OrganizationID) == "" ||
		strings.TrimSpace(s.CustomerRID) == "" || strings.TrimSpace(s.SubscriptionRID) == "" ||
		s.OccurredAt.IsZero() {
		return fmt.Errorf("%w: provider subscription state is incomplete", ErrInvalidSyncState)
	}
	return nil
}

// ParseSubscriptionStatus maps a Stripe subscription status. Unknown values are rejected.
func ParseSubscriptionStatus(raw string) (SubscriptionStatus, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "trialing":
		return SubscriptionTrialing, nil
	case "active":
		return SubscriptionActive, nil
	case "past_due":
		return SubscriptionPastDue, nil
	case "incomplete":
		return SubscriptionIncomplete, nil
	case "paused":
		return SubscriptionPaused, nil
	case "canceled":
		return SubscriptionCanceled, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownProviderStatus, raw)
	}
}
