//go:build integration

package billing

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestHTTPAPI_Billing_WebhookRejectsMissingSignature(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/webhooks/stripe", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestHTTPAPI_Billing_SubscriptionOmitsRemoteIDs(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-sub-%d", time.Now().UnixNano()))
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/billing/subscription", nil, sess.AccessToken, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("subscription: %d %s", res.StatusCode, raw)
	}
	body := string(raw)
	for _, secret := range []string{"customer_rid", "subscription_rid"} {
		if strings.Contains(body, secret) {
			t.Fatalf("leaked %s: %s", secret, body)
		}
	}
}
