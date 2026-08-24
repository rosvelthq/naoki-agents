package stripe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"

	"github.com/stripe/stripe-go/v82"

	"naokiagents/service/core/ports/output"
)

type Adapter struct {
	client *stripe.Client
}

func New(secretKey string) *Adapter {
	if secretKey == "" {
		panic("stripe billing adapter: secret key is required")
	}
	return &Adapter{client: stripe.NewClient(secretKey)}
}

var _ output.BillingProvider = (*Adapter)(nil)

func CustomerIdempotencyKey(organizationID string) string {
	return "billing:customer:" + organizationID
}

func CheckoutIdempotencyKey(organizationID, priceRID string, quantity int64) string {
	return "billing:checkout:" + organizationID + ":" + priceRID + ":" + strconv.FormatInt(quantity, 10)
}

func (a *Adapter) EnsureCustomer(ctx context.Context, req output.BillingCustomerRequest) (string, error) {
	params := &stripe.CustomerCreateParams{
		Name: stripe.String(req.OrganizationName),
	}
	params.AddMetadata("organization_id", req.OrganizationID)
	params.SetIdempotencyKey(CustomerIdempotencyKey(req.OrganizationID))
	cust, err := a.client.V1Customers.Create(ctx, params)
	if err != nil {
		return "", MapProviderError(err)
	}
	return cust.ID, nil
}

func (a *Adapter) CreateCheckoutSession(ctx context.Context, req output.BillingCheckoutRequest) (output.BillingSession, error) {
	params := &stripe.CheckoutSessionCreateParams{
		Mode:                 stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		Customer:             stripe.String(req.CustomerRID),
		SuccessURL:           stripe.String(req.SuccessURL),
		CancelURL:            stripe.String(req.CancelURL),
		AllowPromotionCodes:  stripe.Bool(true),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{Price: stripe.String(req.PriceRID), Quantity: stripe.Int64(req.Quantity)},
		},
		SubscriptionData: &stripe.CheckoutSessionCreateSubscriptionDataParams{},
	}
	params.AddMetadata("organization_id", req.OrganizationID)
	params.SubscriptionData.AddMetadata("organization_id", req.OrganizationID)
	params.SetIdempotencyKey(CheckoutIdempotencyKey(req.OrganizationID, req.PriceRID, req.Quantity))
	sess, err := a.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return output.BillingSession{}, MapProviderError(err)
	}
	return output.BillingSession{URL: sess.URL}, nil
}

func (a *Adapter) CreatePortalSession(ctx context.Context, req output.BillingPortalRequest) (output.BillingSession, error) {
	params := &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(req.CustomerRID),
		ReturnURL: stripe.String(req.ReturnURL),
	}
	sess, err := a.client.V1BillingPortalSessions.Create(ctx, params)
	if err != nil {
		return output.BillingSession{}, MapProviderError(err)
	}
	return output.BillingSession{URL: sess.URL}, nil
}

func (a *Adapter) UpdateSubscriptionQuantity(ctx context.Context, subscriptionRID string, quantity int64) error {
	sub, err := a.client.V1Subscriptions.Retrieve(ctx, subscriptionRID, nil)
	if err != nil {
		return MapProviderError(err)
	}
	if sub.Items == nil || len(sub.Items.Data) != 1 {
		return fmt.Errorf("stripe subscription %s must have exactly one item", subscriptionRID)
	}
	params := &stripe.SubscriptionUpdateParams{
		Items: []*stripe.SubscriptionUpdateItemParams{
			{ID: stripe.String(sub.Items.Data[0].ID), Quantity: stripe.Int64(quantity)},
		},
	}
	_, err = a.client.V1Subscriptions.Update(ctx, subscriptionRID, params)
	if err != nil {
		return MapProviderError(err)
	}
	return nil
}

func MapProviderError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", output.ErrInfrastructure, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %w", output.ErrInfrastructure, err)
	}
	var stripeErr *stripe.Error
	if errors.As(err, &stripeErr) {
		if stripeErr.HTTPStatusCode == 429 || stripeErr.HTTPStatusCode >= 500 {
			return fmt.Errorf("%w: %w", output.ErrInfrastructure, err)
		}
	}
	return err
}
