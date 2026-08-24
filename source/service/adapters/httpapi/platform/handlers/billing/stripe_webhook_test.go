package billing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"

	billinghttp "naokiagents/service/adapters/httpapi/platform/handlers/billing"
	"naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
)

const stripeTestSecret = "whsec_test_naoki"

func TestStripeWebhook_MissingSignature(t *testing.T) {
	h := newStripeHandler(t, &webhookRecorder{})
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	h.Stripe(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestStripeWebhook_InvalidSignature(t *testing.T) {
	h := newStripeHandler(t, &webhookRecorder{})
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", "t=1,v1=deadbeef")
	rec := httptest.NewRecorder()
	h.Stripe(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStripeWebhook_JWTDoesNotSubstituteSignature(t *testing.T) {
	h := newStripeHandler(t, &webhookRecorder{})
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.e30.sig")
	rec := httptest.NewRecorder()
	h.Stripe(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestStripeWebhook_UnsupportedEventAccepted(t *testing.T) {
	rec := &webhookRecorder{}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_ping", "ping", map[string]any{"id": "obj_1"}))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if rec.checkoutApplied || rec.subscriptionApplied {
		t.Fatal("unsupported event must not apply")
	}
}

func TestStripeWebhook_CheckoutCompleted(t *testing.T) {
	rec := &webhookRecorder{claim: true}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_cs", "checkout.session.completed", map[string]any{
		"id":           "cs_1",
		"customer":     "cus_1",
		"subscription": "sub_1",
		"metadata":     map[string]string{"organization_id": "org-1"},
	}))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if !rec.checkoutApplied {
		t.Fatal("expected checkout apply")
	}
}

func TestStripeWebhook_SubscriptionEvents(t *testing.T) {
	for _, eventType := range []string{
		"customer.subscription.created",
		"customer.subscription.updated",
		"customer.subscription.deleted",
	} {
		t.Run(eventType, func(t *testing.T) {
			rec := &webhookRecorder{claim: true}
			h := newStripeHandler(t, rec)
			rr := postSigned(t, h, stripeEvent("evt_"+eventType, eventType, subscriptionObject(1)))
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
			}
			if !rec.subscriptionApplied {
				t.Fatal("expected subscription apply")
			}
		})
	}
}

func TestStripeWebhook_Duplicate(t *testing.T) {
	rec := &webhookRecorder{claim: false}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_dup", "checkout.session.completed", map[string]any{
		"id":           "cs_1",
		"customer":     "cus_1",
		"subscription": "sub_1",
		"metadata":     map[string]string{"organization_id": "org-1"},
	}))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if rec.checkoutApplied {
		t.Fatal("duplicate must not apply")
	}
}

func TestStripeWebhook_ZeroOrMultipleItems(t *testing.T) {
	for _, n := range []int{0, 2} {
		t.Run(fmt.Sprintf("items=%d", n), func(t *testing.T) {
			rec := &webhookRecorder{claim: true}
			h := newStripeHandler(t, rec)
			rr := postSigned(t, h, stripeEvent("evt_items", "customer.subscription.updated", subscriptionObject(n)))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
			}
			if rec.subscriptionApplied {
				t.Fatal("must not apply")
			}
		})
	}
}

func TestStripeWebhook_ZeroPeriodEnd(t *testing.T) {
	obj := subscriptionObject(1)
	items := obj["items"].(map[string]any)["data"].([]map[string]any)
	items[0]["current_period_end"] = 0
	rec := &webhookRecorder{claim: true}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_period", "customer.subscription.updated", obj))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if rec.subscriptionApplied {
		t.Fatal("must not apply")
	}
}

func TestStripeWebhook_LegacySubscriptionPeriod(t *testing.T) {
	// Pre-basil webhook payloads keep periods on the subscription, not the item.
	now := time.Now().Unix()
	obj := subscriptionObject(1)
	items := obj["items"].(map[string]any)["data"].([]map[string]any)
	items[0]["current_period_start"] = 0
	items[0]["current_period_end"] = 0
	obj["current_period_start"] = now
	obj["current_period_end"] = now + 86400
	obj["start_date"] = now
	rec := &webhookRecorder{claim: true}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_legacy_period", "customer.subscription.updated", obj))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if !rec.subscriptionApplied {
		t.Fatal("expected subscription apply with legacy periods")
	}
}

func TestStripeWebhook_PermanentErrorIs400(t *testing.T) {
	rec := &webhookRecorder{claim: true, applyErr: billing.ErrCustomerConflict}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_conflict", "checkout.session.completed", map[string]any{
		"id":           "cs_1",
		"customer":     "cus_1",
		"subscription": "sub_1",
		"metadata":     map[string]string{"organization_id": "org-1"},
	}))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestStripeWebhook_PlanNotFoundIs500(t *testing.T) {
	rec := &webhookRecorder{claim: true, applyErr: billing.ErrPlanNotFound}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_plan", "customer.subscription.updated", subscriptionObject(1)))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestStripeWebhook_TransientErrorIs500(t *testing.T) {
	rec := &webhookRecorder{claim: true, applyErr: errors.New("db down")}
	h := newStripeHandler(t, rec)
	rr := postSigned(t, h, stripeEvent("evt_tx", "checkout.session.completed", map[string]any{
		"id":           "cs_1",
		"customer":     "cus_1",
		"subscription": "sub_1",
		"metadata":     map[string]string{"organization_id": "org-1"},
	}))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestStripeWebhook_NilUseCaseIs500(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, stripeTestSecret)
	rr := postSigned(t, h, stripeEvent("evt_nil", "checkout.session.completed", map[string]any{
		"id":           "cs_1",
		"customer":     "cus_1",
		"subscription": "sub_1",
		"metadata":     map[string]string{"organization_id": "org-1"},
	}))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

func newStripeHandler(t *testing.T, rec *webhookRecorder) *billinghttp.Handler {
	t.Helper()
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) { return ctx, tx, nil },
	}
	return billinghttp.NewHandler(
		nil,
		checkout.NewUseCase(txMgr, rec, rec),
		subscriptionwebhook.NewUseCase(txMgr, rec, rec),
		stripeTestSecret,
	)
}

func postSigned(t *testing.T, h *billinghttp.Handler, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: stripeTestSecret})
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(signed.Payload))
	req.Header.Set("Stripe-Signature", signed.Header)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Stripe(rec, req)
	return rec
}

func stripeEvent(id, eventType string, object map[string]any) []byte {
	raw, err := json.Marshal(map[string]any{
		"id":          id,
		"object":      "event",
		"type":        eventType,
		"api_version": stripe.APIVersion,
		"created":     time.Now().Unix(),
		"data":        map[string]any{"object": object},
	})
	if err != nil {
		panic(err)
	}
	return raw
}

func subscriptionObject(itemCount int) map[string]any {
	items := make([]map[string]any, 0, itemCount)
	for i := 0; i < itemCount; i++ {
		items = append(items, map[string]any{
			"id":                   fmt.Sprintf("si_%d", i),
			"quantity":             1,
			"current_period_start": time.Now().Unix(),
			"current_period_end":   time.Now().Add(24 * time.Hour).Unix(),
			"price":                map[string]any{"id": "price_pro"},
		})
	}
	return map[string]any{
		"id":                   "sub_1",
		"status":               "active",
		"customer":             "cus_1",
		"cancel_at_period_end": false,
		"metadata":             map[string]string{"organization_id": "org-1"},
		"items":                map[string]any{"object": "list", "data": items},
	}
}

type webhookRecorder struct {
	claim               bool
	checkoutApplied     bool
	subscriptionApplied bool
	applyErr            error
}

func (r *webhookRecorder) Claim(context.Context, string, string, time.Time) (bool, error) {
	return r.claim, nil
}
func (r *webhookRecorder) EnsureForOrganization(context.Context, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (r *webhookRecorder) ApplyCheckoutState(context.Context, billing.CheckoutState) error {
	if r.applyErr != nil {
		return r.applyErr
	}
	r.checkoutApplied = true
	return nil
}
func (r *webhookRecorder) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	if r.applyErr != nil {
		return r.applyErr
	}
	r.subscriptionApplied = true
	return nil
}
func (r *webhookRecorder) QueueSeatSync(context.Context, string) error { return nil }
func (r *webhookRecorder) SyncSeats(context.Context, string) error     { return nil }
