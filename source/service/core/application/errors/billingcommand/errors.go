package billingcommand

import "errors"

var (
	ErrInvalidPlanSelection         = errors.New("invalid plan selection")
	ErrSubscriptionManagedInPortal  = errors.New("subscription is managed in the billing portal")
	ErrCustomerNotProvisioned       = errors.New("billing customer is not provisioned")
	ErrOrganizationIDRequired       = errors.New("organization id is required")
	ErrInvalidBillingURL            = errors.New("invalid billing url")
	ErrUnsupportedWebhookEvent      = errors.New("unsupported billing webhook event")
	ErrInvalidWebhookPayload        = errors.New("invalid billing webhook payload")
)
