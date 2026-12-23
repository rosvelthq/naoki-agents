package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/billing"
)

const subscriptionSelect = `
SELECT
	s.organization_id, s.customer_rid, s.subscription_rid, s.status, s.seats,
	s.current_period_start, s.current_period_end, s.cancel_at_period_end,
	s.provider_created_at, s.synced_at,
	p.id, p.code, p.interval, p.billing_mode, p.name, p.description,
	p.product_rid, p.price_rid, p.unit_amount_cents, p.currency, p.limits,
	p.is_public, p.active, p.sort
FROM bil_subscriptions s
JOIN bil_plans p ON p.id = s.plan_id
`

func (r *Repository) EnsureFree(ctx context.Context, organizationID, freePlanID string) (billing.Subscription, error) {
	if organizationID == "" || freePlanID == "" {
		return billing.Subscription{}, fmt.Errorf("organization_id and free plan id are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO bil_subscriptions (organization_id, plan_id, status, seats)
		 VALUES ($1, $2, 'ACTIVE', 1)
		 ON CONFLICT (organization_id) DO NOTHING`,
		organizationID, freePlanID,
	)
	if err != nil {
		return billing.Subscription{}, fmt.Errorf("ensure free bil_subscriptions: %w", err)
	}
	sub, err := r.GetByOrganization(ctx, organizationID)
	if err != nil {
		return billing.Subscription{}, err
	}
	if sub == nil {
		return billing.Subscription{}, fmt.Errorf("ensure free bil_subscriptions: row missing after insert")
	}
	return *sub, nil
}

func (r *Repository) GetByOrganization(ctx context.Context, organizationID string) (*billing.Subscription, error) {
	if organizationID == "" {
		return nil, errOrganizationIDRequired
	}
	row := r.pg.Conn(ctx).QueryRowContext(ctx, subscriptionSelect+` WHERE s.organization_id = $1`, organizationID)
	return scanSubscriptionPtr(row)
}

func (r *Repository) GetBySubscriptionRID(ctx context.Context, subscriptionRID string) (*billing.Subscription, error) {
	if subscriptionRID == "" {
		return nil, fmt.Errorf("subscription_rid is required")
	}
	row := r.pg.Conn(ctx).QueryRowContext(ctx, subscriptionSelect+` WHERE s.subscription_rid = $1`, subscriptionRID)
	return scanSubscriptionPtr(row)
}

func (r *Repository) SetCustomerRID(ctx context.Context, organizationID, customerRID string) error {
	if organizationID == "" || customerRID == "" {
		return fmt.Errorf("organization_id and customer_rid are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE bil_subscriptions SET customer_rid = $2 WHERE organization_id = $1`,
		organizationID, customerRID,
	)
	if err != nil {
		return fmt.Errorf("set customer_rid: %w", err)
	}
	return nil
}

func (r *Repository) ClearCustomerRID(ctx context.Context, organizationID string) error {
	if organizationID == "" {
		return fmt.Errorf("organization_id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE bil_subscriptions SET customer_rid = NULL WHERE organization_id = $1`,
		organizationID,
	)
	if err != nil {
		return fmt.Errorf("clear customer_rid: %w", err)
	}
	return nil
}

func (r *Repository) BindCheckout(ctx context.Context, state billing.CheckoutState) error {
	if err := state.Validate(); err != nil {
		return err
	}
	// Bind remote ids only. Plan/status/synced_at are applied separately via
	// GetSubscription + ApplyProviderState on the same checkout webhook.
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE bil_subscriptions
		SET customer_rid = $2, subscription_rid = $3
		WHERE organization_id = $1`,
		state.OrganizationID, state.CustomerRID, state.SubscriptionRID,
	)
	if err != nil {
		return fmt.Errorf("bind checkout: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("bind checkout rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("%w: checkout bind matched no row", billing.ErrSubscriptionMissing)
	}
	return nil
}

func (r *Repository) ApplyProviderState(ctx context.Context, state billing.ProviderSubscriptionState, pkg billing.Package) error {
	if err := state.Validate(); err != nil {
		return err
	}
	if pkg.ID == "" {
		return fmt.Errorf("plan id is required")
	}
	status := state.Status
	var subscriptionRID any = state.SubscriptionRID
	if state.Deleted {
		status = billing.SubscriptionCanceled
		subscriptionRID = nil
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE bil_subscriptions
		SET plan_id = $2,
		    status = $3,
		    seats = $4,
		    current_period_start = $5,
		    current_period_end = $6,
		    cancel_at_period_end = $7,
		    synced_at = $8,
		    subscription_rid = $9
		WHERE organization_id = $1
		  AND (synced_at IS NULL OR synced_at <= $8)`,
		state.OrganizationID, pkg.ID, status, state.Seats,
		nullTime(state.CurrentPeriodStart), nullTime(state.CurrentPeriodEnd),
		state.CancelAtPeriodEnd, state.OccurredAt, subscriptionRID,
	)
	if err != nil {
		return fmt.Errorf("apply provider state: %w", err)
	}
	// Zero rows: a newer Stripe event already won. The org row was loaded by
	// the caller; keep success so the webhook claim commits.
	return nil
}

func (r *Repository) UpdateSeats(ctx context.Context, organizationID string, seats int64) error {
	if organizationID == "" || seats < 1 {
		return fmt.Errorf("organization_id and seats >= 1 are required")
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE bil_subscriptions
		SET seats = $2
		WHERE organization_id = $1`,
		organizationID, seats,
	)
	if err != nil {
		return fmt.Errorf("update seats: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update seats rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("%w: seat update matched no row", billing.ErrSubscriptionMissing)
	}
	return nil
}

func scanSubscriptionPtr(row interface{ Scan(dest ...any) error }) (*billing.Subscription, error) {
	sub, err := scanSubscription(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &sub, nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func scanSubscription(row interface{ Scan(dest ...any) error }) (billing.Subscription, error) {
	var (
		s           billing.Subscription
		customer    sql.NullString
		subRID      sql.NullString
		periodStart sql.NullTime
		periodEnd   sql.NullTime
		providerAt  sql.NullTime
		syncedAt    sql.NullTime
		productRID  sql.NullString
		priceRID    sql.NullString
		limitsRaw   []byte
	)
	if err := row.Scan(
		&s.OrganizationID, &customer, &subRID, &s.Status, &s.Seats,
		&periodStart, &periodEnd, &s.CancelAtPeriodEnd, &providerAt, &syncedAt,
		&s.Package.ID, &s.Package.Code, &s.Package.Interval, &s.Package.BillingMode,
		&s.Package.Name, &s.Package.Description, &productRID, &priceRID,
		&s.Package.UnitAmountCents, &s.Package.Currency, &limitsRaw,
		&s.Package.IsPublic, &s.Package.Active, &s.Package.Sort,
	); err != nil {
		return billing.Subscription{}, fmt.Errorf("scan bil_subscriptions: %w", err)
	}
	s.CustomerRID = customer.String
	s.SubscriptionRID = subRID.String
	s.CurrentPeriodStart = nullTimePtr(periodStart)
	s.CurrentPeriodEnd = nullTimePtr(periodEnd)
	s.ProviderCreatedAt = nullTimePtr(providerAt)
	s.SyncedAt = nullTimePtr(syncedAt)
	s.Package.ProductRID = productRID.String
	s.Package.PriceRID = priceRID.String
	if len(limitsRaw) > 0 {
		if err := json.Unmarshal(limitsRaw, &s.Package.Limits); err != nil {
			return billing.Subscription{}, fmt.Errorf("unmarshal bil_plans.limits: %w", err)
		}
	}
	return s, nil
}

func nullTimePtr(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	t := n.Time
	return &t
}
