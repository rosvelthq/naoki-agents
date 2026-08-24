package billing

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	checkoutwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	"naokiagents/service/core/domain/billing"
)

const stripeWebhookMaxBody = 64 << 10

func (h *Handler) Stripe(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, stripeWebhookMaxBody)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
		return
	}
	sig := r.Header.Get("Stripe-Signature")
	if sig == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}
	// Account-default Stripe API versions (e.g. clover) may differ from
	// stripe-go's pinned train (basil). Signature check still runs; ignore
	// version mismatch so deliveries are not rejected as "invalid signature".
	// Prefer creating the WebhookEndpoint with api_version matching stripe-go.
	event, err := webhook.ConstructEventWithOptions(payload, sig, h.stripeWebhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	switch event.Type {
	case "checkout.session.completed":
		state, err := checkoutStateFromEvent(event)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
			return
		}
		if h.checkoutWebhook == nil {
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
		_, err = h.checkoutWebhook.Execute(r.Context(), checkoutwebhook.Command{CheckoutState: state})
		if err != nil {
			writeStripeWebhookExecuteError(w, err)
			return
		}
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		state, err := subscriptionStateFromEvent(event)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
			return
		}
		if h.subscriptionWebhook == nil {
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
		_, err = h.subscriptionWebhook.Execute(r.Context(), subscriptionwebhook.Command{
			ProviderSubscriptionState: state,
			EventType:                 string(event.Type),
		})
		if err != nil {
			writeStripeWebhookExecuteError(w, err)
			return
		}
	default:
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}

func writeStripeWebhookExecuteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, billing.ErrCustomerConflict),
		errors.Is(err, billing.ErrSubscriptionConflict),
		errors.Is(err, billing.ErrInvalidSyncState),
		errors.Is(err, billing.ErrUnknownProviderStatus),
		errors.Is(err, billing.ErrSubscriptionMissing),
		errors.Is(err, billingcommand.ErrUnsupportedWebhookEvent),
		errors.Is(err, billingcommand.ErrInvalidWebhookPayload):
		httputil.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
	default:
		// Includes ErrPlanNotFound: catalog misconfig must be retryable so Stripe
		// redelivers after bil_plans.price_rid is fixed.
		httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
	}
}

func checkoutStateFromEvent(event stripe.Event) (billing.CheckoutState, error) {
	var sess stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &sess); err != nil {
		return billing.CheckoutState{}, err
	}
	orgID := sess.Metadata["organization_id"]
	customerRID := ""
	if sess.Customer != nil {
		customerRID = sess.Customer.ID
	}
	subscriptionRID := ""
	if sess.Subscription != nil {
		subscriptionRID = sess.Subscription.ID
	}
	if orgID == "" || customerRID == "" || subscriptionRID == "" {
		return billing.CheckoutState{}, errors.New("missing checkout fields")
	}
	return billing.CheckoutState{
		EventRID:        event.ID,
		OccurredAt:      time.Unix(event.Created, 0).UTC(),
		OrganizationID:  orgID,
		CustomerRID:     customerRID,
		SubscriptionRID: subscriptionRID,
	}, nil
}

func subscriptionStateFromEvent(event stripe.Event) (billing.ProviderSubscriptionState, error) {
	var sub stripe.Subscription
	if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
		return billing.ProviderSubscriptionState{}, err
	}
	if sub.Items == nil || len(sub.Items.Data) != 1 {
		return billing.ProviderSubscriptionState{}, errors.New("subscription must have exactly one item")
	}
	item := sub.Items.Data[0]
	if item.Price == nil || item.Price.ID == "" {
		return billing.ProviderSubscriptionState{}, errors.New("missing price")
	}
	orgID := sub.Metadata["organization_id"]
	customerRID := ""
	if sub.Customer != nil {
		customerRID = sub.Customer.ID
	}
	status, err := billing.ParseSubscriptionStatus(string(sub.Status))
	if err != nil {
		return billing.ProviderSubscriptionState{}, err
	}
	if orgID == "" || customerRID == "" || sub.ID == "" {
		return billing.ProviderSubscriptionState{}, errors.New("missing subscription fields")
	}
	deleted := event.Type == "customer.subscription.deleted"
	periodStart, periodEnd, err := subscriptionPeriod(item, event.Data.Raw, sub.StartDate)
	if err != nil && !deleted {
		return billing.ProviderSubscriptionState{}, err
	}
	seats := item.Quantity
	if seats < 1 {
		seats = 1
	}
	return billing.ProviderSubscriptionState{
		EventRID:           event.ID,
		OccurredAt:         time.Unix(event.Created, 0).UTC(),
		OrganizationID:     orgID,
		CustomerRID:        customerRID,
		SubscriptionRID:    sub.ID,
		PriceRID:           item.Price.ID,
		Status:             status,
		Seats:              seats,
		CurrentPeriodStart: periodStart,
		CurrentPeriodEnd:   periodEnd,
		CancelAtPeriodEnd:  sub.CancelAtPeriodEnd,
		Deleted:            deleted,
	}, nil
}

// subscriptionPeriod reads billing-cycle timestamps from the subscription item
// (Stripe API 2025-03+ / basil). Older webhook API versions still put them on
// the subscription object; fall back to that raw JSON so paid events are not
// rejected as "missing current period end".
func subscriptionPeriod(item *stripe.SubscriptionItem, raw []byte, startDate int64) (time.Time, time.Time, error) {
	start := int64(0)
	end := int64(0)
	if item != nil {
		start = item.CurrentPeriodStart
		end = item.CurrentPeriodEnd
	}
	if start == 0 || end == 0 {
		var legacy struct {
			CurrentPeriodStart int64 `json:"current_period_start"`
			CurrentPeriodEnd   int64 `json:"current_period_end"`
		}
		_ = json.Unmarshal(raw, &legacy)
		if start == 0 {
			start = legacy.CurrentPeriodStart
		}
		if end == 0 {
			end = legacy.CurrentPeriodEnd
		}
	}
	if start == 0 {
		start = startDate
	}
	if end == 0 {
		return time.Time{}, time.Time{}, errors.New("missing current period end")
	}
	return time.Unix(start, 0).UTC(), time.Unix(end, 0).UTC(), nil
}
