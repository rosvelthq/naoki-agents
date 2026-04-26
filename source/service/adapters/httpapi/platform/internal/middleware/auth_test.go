package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/core/domain/auth"
)

// ---------------------------------------------------------------------------
// Fake AuthProvider
// ---------------------------------------------------------------------------

type fakeAuthProvider struct {
	account *auth.Account
	err     error
}

func (f *fakeAuthProvider) Signup(_ context.Context, _ auth.Credentials) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) Login(_ context.Context, _ auth.Credentials) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) RefreshToken(_ context.Context, _ string) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) Logout(_ context.Context, _ string) error { return nil }
func (f *fakeAuthProvider) ValidateToken(_ context.Context, _ string) (*auth.Account, error) {
	return f.account, f.err
}
func (f *fakeAuthProvider) SendEmailOTP(_ context.Context, _ string) error { return nil }
func (f *fakeAuthProvider) VerifyEmailOTP(_ context.Context, _, _ string) (*auth.Session, error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestAuth_ValidToken(t *testing.T) {
	acct := &auth.Account{ID: "a-1", Name: "Alice", Email: "alice@example.com"}
	provider := &fakeAuthProvider{account: acct}

	var gotAccount *auth.Account
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := authctx.AccountFromContext(r.Context())
		if !ok {
			t.Error("account not found in context")
		}
		gotAccount = a
		w.WriteHeader(http.StatusOK)
	})

	handler := middleware.Auth(provider)(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotAccount == nil {
		t.Fatal("next handler was not called")
	}
	if gotAccount.ID != "a-1" {
		t.Errorf("account ID = %q, want %q", gotAccount.ID, "a-1")
	}
}

func TestAuth_MissingHeader(t *testing.T) {
	provider := &fakeAuthProvider{}
	handler := middleware.Auth(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	assertErrorBody(t, rec, "missing authorization header")
}

func TestAuth_InvalidFormat(t *testing.T) {
	provider := &fakeAuthProvider{}
	handler := middleware.Auth(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	assertErrorBody(t, rec, "invalid authorization format")
}

func TestAuth_InvalidToken(t *testing.T) {
	provider := &fakeAuthProvider{err: errors.New("token expired")}
	handler := middleware.Auth(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer bad-token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	assertErrorBody(t, rec, "invalid token")
}

func TestAuth_MalformedBearerPrefix(t *testing.T) {
	provider := &fakeAuthProvider{}
	handler := middleware.Auth(provider)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	// "Bearer" without a space after it — TrimPrefix won't strip it
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearertoken")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func assertErrorBody(t *testing.T, rec *httptest.ResponseRecorder, wantMsg string) {
	t.Helper()
	var got httputil.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if got.Error != wantMsg {
		t.Errorf("error = %q, want %q", got.Error, wantMsg)
	}
}
