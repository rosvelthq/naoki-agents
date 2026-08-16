package output

import (
	"context"
	"time"
)

// BillingWebhookEventRepository claims a Stripe event id inside the same
// transaction that applies its effect.
//
// Claim inserts event_rid, type, and provider_created_at.
// claimed=true means this transaction owns the event.
// claimed=false with a nil error means the event_rid already exists
// (committed duplicate); do not reapply.
// Any other error must abort. Rolling back the transaction leaves the
// event retryable because the insert is not committed.
type BillingWebhookEventRepository interface {
	Claim(ctx context.Context, eventRID, eventType string, providerCreatedAt time.Time) (claimed bool, err error)
}
