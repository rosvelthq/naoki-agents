//go:build integration

package auth

import (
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

func errorString(t *testing.T, b []byte) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatalf("decode error json: %v", err)
	}
	return body.Error
}

func postJSON(t *testing.T, urlStr, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, urlStr, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestHTTPAPI_Auth_L1_LoginAfterSignup(t *testing.T) {
	integration.SkipIfSignupRouteDisabled(t)
	integration.SkipIfPasswordLoginRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	email := fmt.Sprintf("integration-auth-l1-login-%d@example.com", time.Now().UnixNano())
	signup := httpclient.SignupUser(t, srv.URL, email, httpclient.IntegrationTestPassword)

	loginBody := fmt.Sprintf(`{"email":%q,"password":%q}`, email, httpclient.IntegrationTestPassword)
	res := postJSON(t, srv.URL+"/v1/auth/login", loginBody)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", res.StatusCode, raw)
	}
	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		User         struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatalf("expected access and refresh tokens in login response")
	}
	if out.User.ID != signup.UserID {
		t.Fatalf("user id = %q, want %q", out.User.ID, signup.UserID)
	}
}

func TestHTTPAPI_Auth_L1_RefreshAfterSignup(t *testing.T) {
	integration.SkipIfSignupRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, "auth-l1-refresh")
	refreshBody := fmt.Sprintf(`{"refreshToken":%q}`, sess.RefreshToken)
	res := postJSON(t, srv.URL+"/v1/auth/refresh", refreshBody)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", res.StatusCode, raw)
	}
	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresIn    int    `json:"expiresIn"`
		User         struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode refresh: %v", err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatalf("expected access and refresh tokens after refresh")
	}
	if out.User.ID != sess.UserID {
		t.Fatalf("user id = %q, want %q", out.User.ID, sess.UserID)
	}
}

func TestHTTPAPI_Auth_L1_ListMyOrganizationsAfterSignup(t *testing.T) {
	integration.SkipIfSignupRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, wantOrgID := integration.SignupNewUser(t, srv.URL, "auth-l1-me-orgs")
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/me/organizations", nil, sess.AccessToken, "")
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list me organizations status = %d, body = %s", res.StatusCode, raw)
	}
	var out struct {
		Organizations []struct {
			ID              string `json:"id"`
			Name            string `json:"name"`
			IsAdministrator bool   `json:"isAdministrator"`
		} `json:"organizations"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Organizations) < 1 {
		t.Fatalf("expected at least one organization, got %#v", out.Organizations)
	}
	var found bool
	for _, o := range out.Organizations {
		if o.ID == wantOrgID {
			found = true
			if o.Name != "Personal" {
				t.Fatalf("org name = %q, want Personal", o.Name)
			}
			if !o.IsAdministrator {
				t.Fatal("expected IsAdministrator true for signup org")
			}
			break
		}
	}
	if !found {
		t.Fatalf("org id %q not in %#v", wantOrgID, out.Organizations)
	}
}

func TestHTTPAPI_Auth_L1_LogoutWithBearer(t *testing.T) {
	integration.SkipIfSignupRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, "auth-l1-logout")
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/auth/logout", nil, sess.AccessToken, "")
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204, body = %s", res.StatusCode, raw)
	}
	if len(raw) != 0 {
		t.Fatalf("logout body should be empty, got %q", raw)
	}
}

func TestHTTPAPI_Auth_L2_LogoutMissingAuthorization(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body = %s", res.StatusCode, raw)
	}
	if msg := errorString(t, raw); msg != "missing authorization header" {
		t.Fatalf("error = %q, want missing authorization header", msg)
	}
}

func TestHTTPAPI_Auth_L2_LogoutInvalidAuthorizationFormat(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body = %s", res.StatusCode, raw)
	}
	if msg := errorString(t, raw); msg != "invalid authorization format" {
		t.Fatalf("error = %q, want invalid authorization format", msg)
	}
}

func TestHTTPAPI_Auth_L4_LoginMissingEmailOrPassword(t *testing.T) {
	integration.SkipIfPasswordLoginRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	res := postJSON(t, srv.URL+"/v1/auth/login", `{"email":"","password":"x"}`)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", res.StatusCode, raw)
	}
	if msg := errorString(t, raw); msg != "email and password are required" {
		t.Fatalf("error = %q", msg)
	}
}

func TestHTTPAPI_Auth_L4_LoginWrongPassword(t *testing.T) {
	integration.SkipIfSignupRouteDisabled(t)
	integration.SkipIfPasswordLoginRouteDisabled(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	email := fmt.Sprintf("integration-auth-wrong-pwd-%d@example.com", time.Now().UnixNano())
	httpclient.SignupUser(t, srv.URL, email, httpclient.IntegrationTestPassword)

	loginBody := fmt.Sprintf(`{"email":%q,"password":"definitely-not-the-password"}`, email)
	res := postJSON(t, srv.URL+"/v1/auth/login", loginBody)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body = %s", res.StatusCode, raw)
	}
	if errorString(t, raw) == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestHTTPAPI_Auth_L4_RefreshMissingRefreshToken(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	res := postJSON(t, srv.URL+"/v1/auth/refresh", `{}`)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", res.StatusCode, raw)
	}
	if msg := errorString(t, raw); msg != "refreshToken is required" {
		t.Fatalf("error = %q, want refreshToken is required", msg)
	}
}

func TestHTTPAPI_Auth_L4_RefreshInvalidToken(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	res := postJSON(t, srv.URL+"/v1/auth/refresh", `{"refreshToken":"not-a-valid-refresh-token"}`)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body = %s", res.StatusCode, raw)
	}
	if errorString(t, raw) == "" {
		t.Fatal("expected non-empty error message")
	}
}
