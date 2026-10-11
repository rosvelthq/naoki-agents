package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func newTestClient(t *testing.T, handler http.Handler) (*UserOAuthClient, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c, err := NewUserOAuthClient(UserOAuthConfig{
		ClientID: "cid", ClientSecret: "csecret",
		RedirectURL: "https://naoki.example/callback",
		Scope:       "read:user",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewUserOAuthClient: %v", err)
	}
	// Swap the transport so all absolute github.com URLs resolve to the test
	// server. This is the smallest knob that lets the real client code path
	// run unmodified under tests.
	c.http = &http.Client{Transport: &rewritingTransport{target: srv.URL}}
	return c, srv
}

type rewritingTransport struct{ target string }

func (r *rewritingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(r.target)
	req.URL.Scheme = u.Scheme
	req.URL.Host = u.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestAuthorizeURL_IncludesScopeAndState(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("should not be called")
	}))
	got := c.AuthorizeURL("signed-state")
	if !strings.Contains(got, "state=signed-state") {
		t.Errorf("url missing state: %q", got)
	}
	if !strings.Contains(got, "scope=read") {
		t.Errorf("url missing scope: %q", got)
	}
	if !strings.Contains(got, "client_id=cid") {
		t.Errorf("url missing client id: %q", got)
	}
}

func TestExchangeCode_HappyPath(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "code=the-code") {
				t.Errorf("token request missing code: %s", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "tok-abc",
				"scope":        "read:user, public_repo",
				"token_type":   "bearer",
			})
		case "/user":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 4242, "login": "octocat"})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))

	res, err := c.ExchangeCode(context.Background(), "the-code")
	if err != nil {
		t.Fatalf("ExchangeCode: %v", err)
	}
	if res.AccessToken != "tok-abc" || res.Login != "octocat" || res.ProviderUserID != 4242 {
		t.Errorf("unexpected result: %+v", res)
	}
	if len(res.Scopes) != 2 || res.Scopes[0] != "read:user" || res.Scopes[1] != "public_repo" {
		t.Errorf("scopes parsed wrong: %v", res.Scopes)
	}
}

func TestExchangeCode_ErrorResponse(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "bad_verification_code"})
	}))
	if _, err := c.ExchangeCode(context.Background(), "x"); err == nil {
		t.Fatal("expected error")
	}
}

func TestListUserInstallations_Maps(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/installations" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"installations": []map[string]any{{
				"id":      99,
				"account": map[string]any{"id": 1, "login": "acme", "type": "Organization"},
			}},
		})
	}))
	got, err := c.ListUserInstallations(context.Background(), "user-tok")
	if err != nil {
		t.Fatalf("ListUserInstallations: %v", err)
	}
	if len(got) != 1 || got[0].InstallationRID != "99" || got[0].AccountLogin != "acme" {
		t.Errorf("unexpected: %+v", got)
	}
}

func TestListInstallationRepositories_Maps(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/installations/77/repositories" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer user-tok" {
			t.Errorf("missing bearer token: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"repositories": []map[string]any{
				{"id": 10, "full_name": "acme/one", "private": false, "permissions": map[string]any{"admin": true}},
				{"id": 11, "full_name": "acme/two", "private": true, "permissions": map[string]any{"admin": false}},
			},
		})
	}))
	got, err := c.ListInstallationRepositories(context.Background(), "user-tok", "77")
	if err != nil {
		t.Fatalf("ListInstallationRepositories: %v", err)
	}
	if len(got) != 2 || got[0].FullName != "acme/one" || !got[0].Admin || got[1].Private == false {
		t.Errorf("unexpected: %+v", got)
	}
}

func TestListInstallationRepositories_Paginates(t *testing.T) {
	var pages []string
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/installations/77/repositories" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")
		switch page {
		case "1":
			repos := make([]map[string]any, 0, installationReposPerPage)
			for i := 0; i < installationReposPerPage; i++ {
				repos = append(repos, map[string]any{
					"id": i + 1, "full_name": "acme/r" + strconv.Itoa(i+1),
					"private": false, "permissions": map[string]any{"admin": true},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"repositories": repos})
		case "2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []map[string]any{
					{"id": 101, "full_name": "acme/last", "private": true, "permissions": map[string]any{"admin": false}},
				},
			})
		default:
			t.Fatalf("unexpected page %q", page)
		}
	}))
	got, err := c.ListInstallationRepositories(context.Background(), "user-tok", "77")
	if err != nil {
		t.Fatalf("ListInstallationRepositories: %v", err)
	}
	if len(pages) != 2 || pages[0] != "1" || pages[1] != "2" {
		t.Fatalf("pages requested = %v, want [1 2]", pages)
	}
	if len(got) != installationReposPerPage+1 {
		t.Fatalf("got %d repos, want %d", len(got), installationReposPerPage+1)
	}
	if got[installationReposPerPage].FullName != "acme/last" {
		t.Errorf("last repo = %+v", got[installationReposPerPage])
	}
}

func TestListInstallationRepositories_EmptyID(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("should not be called")
	}))
	if _, err := c.ListInstallationRepositories(context.Background(), "tok", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestRefreshToken_TradesForNewPair(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login/oauth/access_token" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "ghr_old" ||
			form.Get("client_id") != "cid" || form.Get("client_secret") != "csecret" {
			t.Errorf("refresh form = %v", form)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ghu_new", "expires_in": 28800,
			"refresh_token": "ghr_new", "refresh_token_expires_in": 15811200,
		})
	}))
	before := time.Now()
	res, err := c.RefreshToken(context.Background(), "ghr_old")
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}
	if res.AccessToken != "ghu_new" || res.RefreshToken != "ghr_new" {
		t.Errorf("tokens = %q / %q", res.AccessToken, res.RefreshToken)
	}
	if res.TokenExpiresAt == nil || res.TokenExpiresAt.Sub(before) < 8*time.Hour-time.Minute {
		t.Errorf("access expiry = %v", res.TokenExpiresAt)
	}
	if res.RefreshTokenExpiresAt == nil || res.RefreshTokenExpiresAt.Sub(before) < 180*24*time.Hour {
		t.Errorf("refresh expiry = %v", res.RefreshTokenExpiresAt)
	}
}

func TestRefreshToken_UsedTokenIsRejected(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "bad_refresh_token"})
	}))
	_, err := c.RefreshToken(context.Background(), "ghr_used")
	if !errors.Is(err, output.ErrVCSUserTokenRejected) {
		t.Fatalf("err = %v, want ErrVCSUserTokenRejected", err)
	}
}

func TestListUserInstallations_ExpiredTokenIsRejected(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	_, err := c.ListUserInstallations(context.Background(), "ghu_expired")
	if !errors.Is(err, output.ErrVCSUserTokenRejected) {
		t.Fatalf("err = %v, want ErrVCSUserTokenRejected", err)
	}
}

func TestListUserInstallations_ServerErrorIsNotRejection(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	_, err := c.ListUserInstallations(context.Background(), "ghu_ok")
	if err == nil || errors.Is(err, output.ErrVCSUserTokenRejected) {
		t.Fatalf("err = %v, want a plain upstream error", err)
	}
}
