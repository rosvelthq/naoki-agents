//go:build integration

package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

type entitlementsBody struct {
	Package struct {
		Code string `json:"code"`
	} `json:"package"`
	Values map[string]struct {
		Limit   any `json:"limit"`
		Current any `json:"current"`
	} `json:"values"`
}

type limitBody struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Feature string `json:"feature"`
	Limit   int64  `json:"limit"`
	Current int64  `json:"current"`
}

func getEntitlements(t *testing.T, baseURL, token, orgID string) entitlementsBody {
	t.Helper()
	res := httpclient.JSONRequest(t, http.MethodGet, baseURL+"/v1/billing/entitlements", nil, token, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("entitlements: %d %s", res.StatusCode, raw)
	}
	return httpclient.DecodeJSON[entitlementsBody](t, raw)
}

func assertLimit(t *testing.T, body []byte, feature string, limit, current int64) {
	t.Helper()
	got := httpclient.DecodeJSON[limitBody](t, body)
	if got.Error != "plan limit reached" || got.Code != "plan_limit_reached" {
		t.Fatalf("402 envelope = %+v", got)
	}
	if got.Feature != feature || got.Limit != limit || got.Current != current {
		t.Fatalf("402 fields = %+v, want feature=%s limit=%d current=%d", got, feature, limit, current)
	}
	raw := string(body)
	for _, secret := range []string{"checkout", "portal", "cus_", "sub_", "price_", "sk_"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("402 leaked %q: %s", secret, raw)
		}
	}
}

func insertOverride(t *testing.T, orgID, key string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	_, err = integration.Dependencies(t).DB.ExecContext(context.Background(),
		`INSERT INTO bil_entitlement_overrides (organization_id, key, value, reason)
		 VALUES ($1, $2, $3::jsonb, 'e2e')
		 ON CONFLICT (organization_id, key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		orgID, key, string(raw),
	)
	if err != nil {
		t.Fatalf("insert override %s: %v", key, err)
	}
}

func createProject(t *testing.T, baseURL, token, orgID, name string) int {
	t.Helper()
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/projects",
		strings.NewReader(fmt.Sprintf(`{"name":%q}`, name)), token, orgID)
	httpclient.ReadBody(t, res)
	return res.StatusCode
}

func TestHTTPAPI_Billing_FreeEntitlements(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-free-%d", time.Now().UnixNano()))
	ent := getEntitlements(t, srv.URL, sess.AccessToken, orgID)
	if ent.Package.Code != "free" {
		t.Fatalf("package = %q", ent.Package.Code)
	}
	want := map[string]float64{
		"seats": 1, "projects": 1, "repositories": 1,
		"tickets": 50, "threads_per_ticket": 3, "mcp_servers": 2,
	}
	for feature, limit := range want {
		got, ok := ent.Values[feature]
		if !ok {
			t.Fatalf("missing %s", feature)
		}
		n, ok := got.Limit.(float64)
		if !ok || n != limit {
			t.Fatalf("%s limit = %#v, want %v", feature, got.Limit, limit)
		}
	}
	seats, _ := ent.Values["seats"].Current.(float64)
	if seats != 1 {
		t.Fatalf("seats current = %#v, want 1", ent.Values["seats"].Current)
	}
}

func TestHTTPAPI_Billing_OverrideReplacesOneFeature(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-ov-%d", time.Now().UnixNano()))
	insertOverride(t, orgID, "projects", 5)
	ent := getEntitlements(t, srv.URL, sess.AccessToken, orgID)
	n, _ := ent.Values["projects"].Limit.(float64)
	if n != 5 {
		t.Fatalf("projects limit = %#v, want 5", ent.Values["projects"].Limit)
	}
	tickets, _ := ent.Values["tickets"].Limit.(float64)
	if tickets != 50 {
		t.Fatalf("tickets limit = %#v, want 50 (override is per-feature)", ent.Values["tickets"].Limit)
	}
}

func TestHTTPAPI_Billing_QuotasLastSlotThen402(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-q-%d", time.Now().UnixNano()))
	token := sess.AccessToken

	if code := createProject(t, srv.URL, token, orgID, "p1"); code != http.StatusCreated {
		t.Fatalf("first project: %d", code)
	}
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects",
		strings.NewReader(`{"name":"p2"}`), token, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("second project: %d %s", res.StatusCode, raw)
	}
	assertLimit(t, raw, "projects", 1, 1)

	insertOverride(t, orgID, "tickets", 1)
	trackers := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, token, orgID)
	projectsRaw := httpclient.ReadBody(t, trackers)
	if trackers.StatusCode != http.StatusOK {
		t.Fatalf("list projects: %d %s", trackers.StatusCode, projectsRaw)
	}
	list := httpclient.DecodeJSON[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, projectsRaw)
	if len(list.Items) < 1 {
		t.Fatal("expected project")
	}
	tr := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+list.Items[0].ID+"/ticket-trackers", nil, token, orgID)
	trRaw := httpclient.ReadBody(t, tr)
	trackerList := httpclient.DecodeJSON[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, trRaw)
	if len(trackerList.Items) < 1 {
		t.Fatal("expected tracker")
	}
	trackerID := trackerList.Items[0].ID

	t1 := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets",
		strings.NewReader(`{"name":"one","description":"first ticket"}`), token, orgID)
	t1Raw := httpclient.ReadBody(t, t1)
	if t1.StatusCode != http.StatusCreated {
		t.Fatalf("first ticket: %d %s", t1.StatusCode, t1Raw)
	}
	ticketID := httpclient.DecodeJSON[map[string]any](t, t1Raw)["id"].(string)
	t2 := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets",
		strings.NewReader(`{"name":"two","description":"second ticket"}`), token, orgID)
	t2Raw := httpclient.ReadBody(t, t2)
	if t2.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("second ticket: %d %s", t2.StatusCode, t2Raw)
	}
	assertLimit(t, t2Raw, "tickets", 1, 1)

	insertOverride(t, orgID, "threads_per_ticket", 1)
	th := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/threads",
		strings.NewReader(`{"type":"DISCUSSION"}`), token, orgID)
	thRaw := httpclient.ReadBody(t, th)
	if th.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("extra thread: %d %s", th.StatusCode, thRaw)
	}
	assertLimit(t, thRaw, "threads_per_ticket", 1, 1)

	insertOverride(t, orgID, "mcp_servers", 1)
	mcp1 := httpclient.JSONRequest(t, http.MethodPut, srv.URL+"/v1/mcp-servers/alpha",
		strings.NewReader(`{"url":"https://mcp.example.com/a"}`), token, orgID)
	if mcp1.StatusCode != http.StatusOK {
		t.Fatalf("first mcp: %d %s", mcp1.StatusCode, httpclient.ReadBody(t, mcp1))
	}
	mcp2 := httpclient.JSONRequest(t, http.MethodPut, srv.URL+"/v1/mcp-servers/beta",
		strings.NewReader(`{"url":"https://mcp.example.com/b"}`), token, orgID)
	mcp2Raw := httpclient.ReadBody(t, mcp2)
	if mcp2.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("second mcp: %d %s", mcp2.StatusCode, mcp2Raw)
	}
	assertLimit(t, mcp2Raw, "mcp_servers", 1, 1)

	upd := httpclient.JSONRequest(t, http.MethodPut, srv.URL+"/v1/mcp-servers/alpha",
		strings.NewReader(`{"url":"https://mcp.example.com/a2"}`), token, orgID)
	if upd.StatusCode != http.StatusOK {
		t.Fatalf("mcp update: %d %s", upd.StatusCode, httpclient.ReadBody(t, upd))
	}
}

func TestHTTPAPI_Billing_UnlimitedOverrideAllowsCreate(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-unl-%d", time.Now().UnixNano()))
	insertOverride(t, orgID, "projects", nil)
	if code := createProject(t, srv.URL, sess.AccessToken, orgID, "u1"); code != http.StatusCreated {
		t.Fatalf("first unlimited project: %d", code)
	}
	if code := createProject(t, srv.URL, sess.AccessToken, orgID, "u2"); code != http.StatusCreated {
		t.Fatalf("second unlimited project: %d", code)
	}
}

func TestHTTPAPI_Billing_OtherOrgDoesNotAffectCount(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	a, orgA := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-oa-%d", time.Now().UnixNano()))
	b, orgB := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-ob-%d", time.Now().UnixNano()))
	if code := createProject(t, srv.URL, a.AccessToken, orgA, "a1"); code != http.StatusCreated {
		t.Fatalf("org A project: %d", code)
	}
	if code := createProject(t, srv.URL, b.AccessToken, orgB, "b1"); code != http.StatusCreated {
		t.Fatalf("org B project: %d", code)
	}
}

func TestHTTPAPI_Billing_InviteSoftAcceptHard(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	owner, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-seat-%d", time.Now().UnixNano()))
	insertOverride(t, orgID, "seats", 2)
	email := fmt.Sprintf("bill-cap-%d@example.com", time.Now().UnixNano())
	member := httpclient.SignupUser(t, srv.URL, email, httpclient.IntegrationTestPassword)
	inv := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/organizations/members/invite",
		stringsReader(fmt.Sprintf(`{"email":%q,"roleName":"member"}`, email)), owner.AccessToken, orgID)
	invRaw := httpclient.ReadBody(t, inv)
	if inv.StatusCode != http.StatusCreated {
		t.Fatalf("invite below seat cap should succeed (pending does not count): %d %s", inv.StatusCode, invRaw)
	}
	insertOverride(t, orgID, "seats", 1)
	token := httpclient.DecodeJSON[map[string]any](t, invRaw)["inviteToken"].(string)
	acc := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/invites/"+token+"/accept", nil, member.AccessToken, "")
	accRaw := httpclient.ReadBody(t, acc)
	if acc.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("accept at seat cap: %d %s", acc.StatusCode, accRaw)
	}
	assertLimit(t, accRaw, "seats", 1, 1)

	invCap := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/organizations/members/invite",
		stringsReader(fmt.Sprintf(`{"email":%q,"roleName":"member"}`, email)), owner.AccessToken, orgID)
	invCapRaw := httpclient.ReadBody(t, invCap)
	if invCap.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("invite at seat cap: %d %s", invCap.StatusCode, invCapRaw)
	}
	assertLimit(t, invCapRaw, "seats", 1, 1)
}

func TestHTTPAPI_Billing_SequentialRequestsRespectLimit(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-seq-%d", time.Now().UnixNano()))
	if code := createProject(t, srv.URL, sess.AccessToken, orgID, "s1"); code != http.StatusCreated {
		t.Fatalf("first: %d", code)
	}
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects",
		strings.NewReader(`{"name":"s2"}`), sess.AccessToken, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("second: %d %s", res.StatusCode, raw)
	}
	assertLimit(t, raw, "projects", 1, 1)
}
