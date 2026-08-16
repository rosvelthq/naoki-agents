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

func TestHTTPAPI_Billing_OwnerCheckoutAndPortal(t *testing.T) {
	seedMockProPrice(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	owner, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-co-%d", time.Now().UnixNano()))

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/billing/checkout",
		strings.NewReader(`{"plan_code":"pro","interval":"month"}`), owner.AccessToken, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("checkout: %d %s", res.StatusCode, raw)
	}
	url := httpclient.DecodeJSON[map[string]string](t, raw)["checkout_url"]
	if !strings.Contains(url, "checkout.stripe.com") {
		t.Fatalf("checkout_url = %q", url)
	}

	portal := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/billing/portal", nil, owner.AccessToken, orgID)
	portalRaw := httpclient.ReadBody(t, portal)
	if portal.StatusCode != http.StatusOK {
		t.Fatalf("portal: %d %s", portal.StatusCode, portalRaw)
	}
}

func TestHTTPAPI_Billing_MemberForbiddenCheckoutPortal(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	owner, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-own-%d", time.Now().UnixNano()))
	memberSess, _ := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-mem-%d", time.Now().UnixNano()))
	integration.AddOrgMemberWithRole(t, integration.Dependencies(t).DB, orgID, memberSess.UserID, "member")

	for _, path := range []string{"/v1/billing/checkout", "/v1/billing/portal"} {
		res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+path, strings.NewReader(`{"plan_code":"pro","interval":"month"}`), memberSess.AccessToken, orgID)
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("%s member status = %d %s", path, res.StatusCode, httpclient.ReadBody(t, res))
		}
	}
	_ = owner
}
