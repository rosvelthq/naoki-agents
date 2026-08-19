package httpclient_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/supabasemanagement/httpclient"
	"naokiagents/service/core/ports/output"
)

func TestExchangeUsesPKCEAndBasicAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "client" || password != "secret" {
			t.Fatal("missing oauth basic auth")
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("code_verifier") != "verifier" || r.Form.Get("grant_type") != "authorization_code" {
			t.Fatalf("form = %#v", r.Form)
		}
		_, _ = w.Write([]byte(`{"access_token":"access","refresh_token":"refresh","expires_in":3600}`))
	}))
	defer server.Close()
	client, err := httpclient.New(httpclient.Config{BaseURL: server.URL, ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := client.ExchangeCode(context.Background(), output.SupabaseOAuthExchange{Code: "code", CodeVerifier: "verifier", RedirectURI: "https://app/callback"})
	if err != nil || tokens.AccessToken != "access" {
		t.Fatalf("tokens = %+v, err = %v", tokens, err)
	}
}

func TestAuthorizeURLDoesNotIncludeDeprecatedScope(t *testing.T) {
	client, err := httpclient.New(httpclient.Config{ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	got := client.AuthorizeURL("state", "challenge")
	if strings.Contains(got, "scope=") || !strings.Contains(got, "code_challenge_method=S256") {
		t.Fatalf("authorize url = %s", got)
	}
}

func TestExchangeReturnsOAuthErrorDescription(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"redirect_uri does not match"}`))
	}))
	defer server.Close()
	client, err := httpclient.New(httpclient.Config{BaseURL: server.URL, ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.ExchangeCode(context.Background(), output.SupabaseOAuthExchange{Code: "code", CodeVerifier: "verifier", RedirectURI: "https://app/callback"})
	if err == nil || !strings.Contains(err.Error(), "invalid_grant") || !strings.Contains(err.Error(), "redirect_uri does not match") {
		t.Fatalf("err = %v", err)
	}
}

func TestAuthConfigGetAndUpdate(t *testing.T) {
	var patched map[string]any
	var method string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/parent/config/auth":
			_, _ = w.Write([]byte(`{"mailer_otp_length":6,"mailer_templates_magic_link_content":"{{ .Token }}"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/projects/branch/config/auth":
			method = r.Method
			if err := json.NewDecoder(r.Body).Decode(&patched); err != nil {
				t.Fatal(err)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	client, err := httpclient.New(httpclient.Config{BaseURL: server.URL, ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := client.GetProjectConfig(context.Background(), "token", "parent", "/config/auth")
	if err != nil || cfg["mailer_otp_length"] != float64(6) {
		t.Fatalf("get = %#v, err = %v", cfg, err)
	}
	if err := client.UpdateProjectConfig(context.Background(), "token", http.MethodPatch, "branch", "/config/auth", map[string]any{"mailer_otp_length": 6}); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPatch || patched["mailer_otp_length"] != float64(6) {
		t.Fatalf("method = %s patched = %#v", method, patched)
	}
}

func TestCreateBranchSendsPreviewNotPersistent(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/projects/parent/branches" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"branch-id","name":"naoki-ticket","project_ref":"preview","persistent":false}`))
	}))
	defer server.Close()
	client, err := httpclient.New(httpclient.Config{BaseURL: server.URL, ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	branch, err := client.CreateBranch(context.Background(), "token", "parent", "naoki-ticket")
	if err != nil {
		t.Fatal(err)
	}
	if body["branch_name"] != "naoki-ticket" || body["persistent"] != false || body["with_data"] != true {
		t.Fatalf("create body = %#v", body)
	}
	if branch.ID != "branch-id" || branch.ProjectRef != "preview" {
		t.Fatalf("branch = %+v", branch)
	}
}

func TestGetProjectConfigAcceptsPoolerArray(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/parent/config/database/pooler" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"default_pool_size":15,"pool_mode":"transaction"}]`))
	}))
	defer server.Close()
	client, err := httpclient.New(httpclient.Config{BaseURL: server.URL, ClientID: "client", ClientSecret: "secret", RedirectURI: "https://app/callback"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := client.GetProjectConfig(context.Background(), "token", "parent", "/config/database/pooler")
	if err != nil || cfg["default_pool_size"] != float64(15) || cfg["pool_mode"] != "transaction" {
		t.Fatalf("cfg = %#v err = %v", cfg, err)
	}
}
