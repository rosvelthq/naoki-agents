package start

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.PlanCode) == "" || !cmd.Interval.IsValid() {
		return Response{}, billingcommand.ErrInvalidPlanSelection
	}
	if err := requireHTTPSURL(uc.successURL); err != nil {
		return Response{}, fmt.Errorf("%w: success url", billingcommand.ErrInvalidBillingURL)
	}
	if err := requireHTTPSURL(uc.cancelURL); err != nil {
		return Response{}, fmt.Errorf("%w: cancel url", billingcommand.ErrInvalidBillingURL)
	}

	orgID := uc.org.ID()
	org, err := uc.orgs.GetByID(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("load organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("organization not found")
	}

	pkg, err := uc.plans.GetByCodeAndInterval(ctx, cmd.PlanCode, cmd.Interval)
	if err != nil {
		return Response{}, fmt.Errorf("load plan: %w", err)
	}
	if pkg == nil || !pkg.IsPaidCheckoutTarget() {
		return Response{}, billingcommand.ErrInvalidPlanSelection
	}

	sub, err := uc.subs.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("load subscription: %w", err)
	}
	if sub == nil {
		return Response{}, billing.ErrSubscriptionMissing
	}
	if sub.SubscriptionRID != "" && sub.Status.IsPaidEffective() {
		return Response{}, billingcommand.ErrSubscriptionManagedInPortal
	}

	members, err := uc.orgs.CountActiveMembers(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("count members: %w", err)
	}
	quantity := int64(1)
	if pkg.BillingMode == billing.BillingModePerSeat {
		quantity = members
		if quantity < 1 {
			quantity = 1
		}
	}

	customerRID := sub.CustomerRID
	if customerRID == "" {
		customerRID, err = uc.ensureCustomer(ctx, orgID, org.Name, false)
		if err != nil {
			return Response{}, err
		}
	}

	sess, err := uc.createCheckout(ctx, orgID, customerRID, pkg.PriceRID, quantity)
	if err == nil {
		return Response{CheckoutURL: sess.URL}, nil
	}
	if !errors.Is(err, output.ErrBillingCustomerMissing) {
		return Response{}, err
	}

	// Ghost/deleted Stripe customer: clear local id, create a replacement, retry once.
	if clearErr := uc.subs.ClearCustomerRID(ctx, orgID); clearErr != nil {
		return Response{}, fmt.Errorf("clear ghost customer: %w", clearErr)
	}
	customerRID, err = uc.ensureCustomer(ctx, orgID, org.Name, true)
	if err != nil {
		return Response{}, err
	}
	sess, err = uc.createCheckout(ctx, orgID, customerRID, pkg.PriceRID, quantity)
	if err != nil {
		return Response{}, err
	}
	return Response{CheckoutURL: sess.URL}, nil
}

func (uc *UseCase) ensureCustomer(ctx context.Context, orgID, orgName string, forceNew bool) (string, error) {
	customerRID, err := uc.provider.EnsureCustomer(ctx, output.BillingCustomerRequest{
		OrganizationID:   orgID,
		OrganizationName: orgName,
		ForceNew:         forceNew,
	})
	if err != nil {
		return "", err
	}
	if err := uc.subs.SetCustomerRID(ctx, orgID, customerRID); err != nil {
		return "", fmt.Errorf("persist customer: %w", err)
	}
	return customerRID, nil
}

func (uc *UseCase) createCheckout(ctx context.Context, orgID, customerRID, priceRID string, quantity int64) (output.BillingSession, error) {
	return uc.provider.CreateCheckoutSession(ctx, output.BillingCheckoutRequest{
		OrganizationID: orgID,
		CustomerRID:    customerRID,
		PriceRID:       priceRID,
		Quantity:       quantity,
		SuccessURL:     uc.successURL,
		CancelURL:      uc.cancelURL,
	})
}

func requireHTTPSURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !u.IsAbs() || u.Host == "" {
		return billingcommand.ErrInvalidBillingURL
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1") {
		return nil
	}
	return billingcommand.ErrInvalidBillingURL
}
