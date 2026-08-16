//go:build integration

package billing

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestHTTPAPI_Billing_WebhookJWTDoesNotSubstituteSignature(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-jwt-%d", time.Now().UnixNano()))
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/webhooks/stripe", strings.NewReader(`{"id":"evt_1"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+sess.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestHTTPAPI_Billing_SignedWebhookUpdatesAndReplay(t *testing.T) {
	seedMockProPrice(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	_, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-wh-%d", time.Now().UnixNano()))
	n := time.Now().UnixNano()
	subRID := fmt.Sprintf("sub_e2e_%d", n)
	cusRID := fmt.Sprintf("cus_e2e_%d", n)
	eventID := fmt.Sprintf("evt_e2e_%d", n)
	payload := stripeEventJSON(eventID, "customer.subscription.created",
		subscriptionObject(orgID, subRID, cusRID, "active", 1))

	res := postSignedStripe(t, srv.URL, payload)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("webhook: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}
	res.Body.Close()
	if got := subscriptionRID(t, orgID); got != subRID {
		t.Fatalf("subscription_rid = %q", got)
	}

	replay := postSignedStripe(t, srv.URL, payload)
	if replay.StatusCode != http.StatusOK {
		t.Fatalf("replay: %d %s", replay.StatusCode, httpclient.ReadBody(t, replay))
	}
	replay.Body.Close()

	old := stripeEventJSONAt(eventID+"_old", "customer.subscription.updated", time.Now().Add(-48*time.Hour),
		subscriptionObject(orgID, subRID, cusRID, "past_due", 1))
	oldRes := postSignedStripe(t, srv.URL, old)
	if oldRes.StatusCode != http.StatusOK {
		t.Fatalf("old event: %d %s", oldRes.StatusCode, httpclient.ReadBody(t, oldRes))
	}
	oldRes.Body.Close()

	var status string
	err := integration.Dependencies(t).DB.QueryRowContext(context.Background(),
		`SELECT status FROM bil_subscriptions WHERE organization_id = $1`, orgID,
	).Scan(&status)
	if err != nil {
		t.Fatal(err)
	}
	if status != "ACTIVE" {
		t.Fatalf("old event reverted status to %s", status)
	}
}
