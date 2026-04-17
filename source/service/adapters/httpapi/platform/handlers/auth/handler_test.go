package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authhandler "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	listorganizations "naokiagents/service/core/application/usecases/accounts/listorganizations"
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

type fakeAuthProvider struct {
	signupFn        func(ctx context.Context, creds domainauth.Credentials) (*domainauth.Session, error)
	loginFn         func(ctx context.Context, creds domainauth.Credentials) (*domainauth.Session, error)
	refreshTokenFn  func(ctx context.Context, token string) (*domainauth.Session, error)
	logoutFn        func(ctx context.Context, token string) error
	validateTokenFn func(ctx context.Context, token string) (*domainauth.Account, error)
}

func (f *fakeAuthProvider) Signup(ctx context.Context, c domainauth.Credentials) (*domainauth.Session, error) {
	return f.signupFn(ctx, c)
}
func (f *fakeAuthProvider) Login(ctx context.Context, c domainauth.Credentials) (*domainauth.Session, error) {
	return f.loginFn(ctx, c)
}
func (f *fakeAuthProvider) RefreshToken(ctx context.Context, t string) (*domainauth.Session, error) {
	return f.refreshTokenFn(ctx, t)
}
func (f *fakeAuthProvider) Logout(ctx context.Context, t string) error { return f.logoutFn(ctx, t) }
func (f *fakeAuthProvider) ValidateToken(ctx context.Context, t string) (*domainauth.Account, error) {
	return f.validateTokenFn(ctx, t)
}

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

type fakeTxManager struct{}

func (fakeTxManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	return ctx, fakeTx{}, nil
}

type fakeAccountRepo struct{}

func (fakeAccountRepo) Create(_ context.Context, _ domainauth.Account) error { return nil }
func (fakeAccountRepo) Exists(_ context.Context, _ string) (bool, error)     { return true, nil }

type fakeOrgRepo struct{}

func (fakeOrgRepo) Create(_ context.Context, _ organization.Organization) (string, error) {
	return "org-1", nil
}
func (fakeOrgRepo) AddMember(_ context.Context, _, _ string) error { return nil }
func (fakeOrgRepo) IsMember(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}
func (fakeOrgRepo) ListByAccount(_ context.Context, accountID string) ([]organization.Organization, error) {
	return []organization.Organization{
		{ID: "org-1", Name: "Personal", AdministratorAccount: accountID},
	}, nil
}

func testSession() *domainauth.Session {
	return &domainauth.Session{
		AccessToken: "access", RefreshToken: "refresh", ExpiresIn: 3600,
		User: domainauth.Account{ID: "a-1", Email: "alice@example.com"},
	}
}

func happyAuthProvider() *fakeAuthProvider {
	return &fakeAuthProvider{
		signupFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return testSession(), nil
		},
		loginFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return testSession(), nil
		},
		refreshTokenFn: func(_ context.Context, _ string) (*domainauth.Session, error) {
			return testSession(), nil
		},
		logoutFn:        func(_ context.Context, _ string) error { return nil },
		validateTokenFn: func(_ context.Context, _ string) (*domainauth.Account, error) { return nil, nil },
	}
}

func newHandler(authP *fakeAuthProvider) *authhandler.Handler {
	orgs := fakeOrgRepo{}
	reg := registeraccount.NewUseCase(authP, fakeTxManager{}, fakeAccountRepo{}, orgs)
	login := loginaccount.NewUseCase(authP, fakeTxManager{}, fakeAccountRepo{}, orgs)
	listOrgs := listorganizations.NewUseCase(orgs)
	return authhandler.NewHandler(authP, reg, login, listOrgs)
}

// ---------------------------------------------------------------------------
// Signup
// ---------------------------------------------------------------------------

func TestSignup_Valid(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"email":"alice@example.com","password":"s3cret"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	var resp map[string]any
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["accessToken"] != "access" {
		t.Errorf("accessToken = %v, want %q", resp["accessToken"], "access")
	}
}

func TestSignup_MissingEmail(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"password":"s3cret"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSignup_MissingPassword(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"email":"alice@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSignup_UseCaseError(t *testing.T) {
	authP := happyAuthProvider()
	authP.signupFn = func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
		return nil, errors.New("email taken")
	}
	h := newHandler(authP)
	body := `{"email":"alice@example.com","password":"s3cret"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------------

func TestLogin_Valid(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"email":"alice@example.com","password":"s3cret"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Login(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var resp map[string]any
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["accessToken"] != "access" {
		t.Errorf("accessToken = %v, want %q", resp["accessToken"], "access")
	}
}

func TestLogin_MissingFields(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"email":"alice@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Login(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLogin_BadCredentials(t *testing.T) {
	authP := happyAuthProvider()
	authP.loginFn = func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
		return nil, errors.New("invalid credentials")
	}
	h := newHandler(authP)
	body := `{"email":"alice@example.com","password":"wrong"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Login(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

// ---------------------------------------------------------------------------
// Refresh
// ---------------------------------------------------------------------------

func TestRefresh_Valid(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"refreshToken":"refresh-tok"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Refresh(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRefresh_MissingToken(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Refresh(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestRefresh_InvalidToken(t *testing.T) {
	authP := happyAuthProvider()
	authP.refreshTokenFn = func(_ context.Context, _ string) (*domainauth.Session, error) {
		return nil, errors.New("token expired")
	}
	h := newHandler(authP)
	body := `{"refreshToken":"expired"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Refresh(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

// ---------------------------------------------------------------------------
// Logout
// ---------------------------------------------------------------------------

func TestLogout_Valid(t *testing.T) {
	h := newHandler(happyAuthProvider())
	acct := &domainauth.Account{ID: "a-1", Email: "alice@example.com"}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	req = req.WithContext(authctx.WithAccount(req.Context(), acct))
	req.Header.Set("Authorization", "Bearer access-tok")
	rec := httptest.NewRecorder()

	h.Logout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestLogout_NotAuthenticated(t *testing.T) {
	h := newHandler(happyAuthProvider())
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	rec := httptest.NewRecorder()

	h.Logout(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestListMyOrganizations_OK(t *testing.T) {
	h := newHandler(happyAuthProvider())
	acct := &domainauth.Account{ID: "a-1", Email: "alice@example.com"}
	req := httptest.NewRequest(http.MethodGet, "/v1/me/organizations", nil)
	req = req.WithContext(authctx.WithAccount(req.Context(), acct))
	req.Header.Set("Authorization", "Bearer access-tok")
	rec := httptest.NewRecorder()

	h.ListMyOrganizations(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want200", rec.Code)
	}
	var out struct {
		Organizations []struct {
			ID              string `json:"id"`
			Name            string `json:"name"`
			IsAdministrator bool   `json:"isAdministrator"`
		} `json:"organizations"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Organizations) != 1 || out.Organizations[0].ID != "org-1" {
		t.Fatalf("organizations = %#v", out.Organizations)
	}
	if !out.Organizations[0].IsAdministrator {
		t.Fatal("want administrator true for personal org")
	}
}

func TestListMyOrganizations_Unauthorized(t *testing.T) {
	h := newHandler(happyAuthProvider())
	req := httptest.NewRequest(http.MethodGet, "/v1/me/organizations", nil)
	rec := httptest.NewRecorder()

	h.ListMyOrganizations(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestLogout_ProviderError(t *testing.T) {
	authP := happyAuthProvider()
	authP.logoutFn = func(_ context.Context, _ string) error { return errors.New("logout failed") }
	h := newHandler(authP)
	acct := &domainauth.Account{ID: "a-1"}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	req = req.WithContext(authctx.WithAccount(req.Context(), acct))
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()

	h.Logout(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
