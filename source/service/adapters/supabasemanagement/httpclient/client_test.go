package httpclient_test

import (
	"context"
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
