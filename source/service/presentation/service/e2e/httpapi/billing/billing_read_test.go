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

func TestHTTPAPI_Billing_ListPlansAndEntitlements(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-read-%d", time.Now().UnixNano()))

	resPlans := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/billing/plans", nil, sess.AccessToken, "")
	rawPlans := httpclient.ReadBody(t, resPlans)
	if resPlans.StatusCode != http.StatusOK {
		t.Fatalf("plans: %d %s", resPlans.StatusCode, rawPlans)
	}
	if strings.Contains(string(rawPlans), "price_rid") || strings.Contains(string(rawPlans), "product_rid") {
		t.Fatalf("plans leaked remote ids: %s", rawPlans)
	}

	resEnt := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/billing/entitlements", nil, sess.AccessToken, orgID)
	rawEnt := httpclient.ReadBody(t, resEnt)
	if resEnt.StatusCode != http.StatusOK {
		t.Fatalf("entitlements: %d %s", resEnt.StatusCode, rawEnt)
	}
	for _, secret := range []string{"customer_rid", "subscription_rid", "price_rid", "product_rid"} {
		if strings.Contains(string(rawEnt), secret) {
			t.Fatalf("entitlements leaked %s: %s", secret, rawEnt)
		}
	}
}
