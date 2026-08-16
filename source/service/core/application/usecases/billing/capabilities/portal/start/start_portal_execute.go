package start

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := requireReturnURL(uc.returnURL); err != nil {
		return Response{}, err
	}
	orgID := uc.org.ID()
	sub, err := uc.subs.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("load subscription: %w", err)
	}
	if sub == nil {
		return Response{}, billing.ErrSubscriptionMissing
	}
	if sub.CustomerRID == "" {
		return Response{}, billingcommand.ErrCustomerNotProvisioned
	}
	sess, err := uc.provider.CreatePortalSession(ctx, output.BillingPortalRequest{
		CustomerRID: sub.CustomerRID,
		ReturnURL:   uc.returnURL,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{PortalURL: sess.URL}, nil
}

func requireReturnURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !u.IsAbs() || u.Host == "" {
		return billingcommand.ErrInvalidBillingURL
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" || (u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1")) {
		return nil
	}
	return billingcommand.ErrInvalidBillingURL
}
