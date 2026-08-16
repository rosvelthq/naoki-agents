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
	"naokiagents/service/core/application/services/authprovision"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	"naokiagents/service/core/application/usecases/testutil"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

func fakeAuthProvision(accts output.AccountRepository, orgs output.OrganizationRepository) authprovision.Service {
	return authprovision.NewService(fakeTxManager{}, accts, orgs, testutil.NewOrganizationProvision(orgs))
}

type fakeAuthProvider struct {
	signupFn        func(ctx context.Context, creds domainauth.Credentials) (*domainauth.Session, error)
	loginFn         func(ctx context.Context, creds domainauth.Credentials) (*domainauth.Session, error)
	refreshTokenFn  func(ctx context.Context, token string) (*domainauth.Session, error)
	logoutFn        func(ctx context.Context, token string) error
	validateTokenFn func(ctx context.Context, token string) (*domainauth.Account, error)
	sendOTPFn       func(ctx context.Context, email string) error
	verifyOTPFn     func(ctx context.Context, email, code string) (*domainauth.Session, error)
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
func (f *fakeAuthProvider) SendEmailOTP(ctx context.Context, email string) error {
	if f.sendOTPFn == nil {
		return nil
	}
	return f.sendOTPFn(ctx, email)
}
func (f *fakeAuthProvider) VerifyEmailOTP(ctx context.Context, email, code string) (*domainauth.Session, error) {
	if f.verifyOTPFn == nil {
		return testSession(), nil
	}
	return f.verifyOTPFn(ctx, email, code)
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
func (fakeAccountRepo) GetEmailsByAccountIDs(_ context.Context, _ []string) (map[string]string, error) {
	return map[string]string{}, nil
}

type fakeOrgRepo struct{}

func (fakeOrgRepo) Create(_ context.Context, _ organization.Organization) (string, error) {
	return "org-1", nil
}
func (fakeOrgRepo) AddMember(_ context.Context, _, _ string) error { return nil }
func (fakeOrgRepo) IsMember(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}
func (fakeOrgRepo) ListByAccount(_ context.Context, accountID string) ([]organization.OrganizationWithMembership, error) {
	return []organization.OrganizationWithMembership{
		{Organization: organization.Organization{ID: "org-1", Name: "Personal", CreatorAccountID: accountID}},
	}, nil
}
func (fakeOrgRepo) GetByID(_ context.Context, _ string) (*organization.Organization, error) {
	return &organization.Organization{ID: "org-1", Name: "Personal"}, nil
}
func (fakeOrgRepo) Update(_ context.Context, _ organization.Organization) error { return nil }
func (fakeOrgRepo) Delete(_ context.Context, _ string) error                    { return nil }
func (fakeOrgRepo) HasActiveProjects(_ context.Context, _ string) (bool, error) { return false, nil }
func (fakeOrgRepo) ListMembers(_ context.Context, _ string) ([]organization.Member, error) {
	return nil, nil
}
func (fakeOrgRepo) GetMember(_ context.Context, _, _ string) (*organization.Member, error) {
	return &organization.Member{IsOrganizationOwner: true}, nil
}
func (fakeOrgRepo) UpdateMember(_ context.Context, _ organization.Member) error { return nil }
func (fakeOrgRepo) RemoveMember(_ context.Context, _, _ string) error           { return nil }
func (fakeOrgRepo) CountOwners(_ context.Context, _ string) (int, error)        { return 1, nil }
func (fakeOrgRepo) GetOrganizationIDByToken(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (fakeOrgRepo) CountActiveMembers(context.Context, string) (int64, error) { return 0, nil }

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
	signupUC := signup.NewUseCase(authP, fakeAuthProvision(fakeAccountRepo{}, orgs))
	signinUC := signin.NewUseCase(authP, fakeAuthProvision(fakeAccountRepo{}, orgs))
	listOrgs := listorganizations.NewUseCase(orgs)
	sendOTP := sendotp.NewUseCase(authP)
	verifyOTP := verifyotp.NewUseCase(authP, fakeAuthProvision(fakeAccountRepo{}, orgs))
	return authhandler.NewHandler(authP, signupUC, signinUC, listOrgs, sendOTP, verifyOTP)
}

// Signup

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

// Login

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

// Refresh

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

// Logout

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

// SendOTP / VerifyOTP

func TestSendOTP_Valid(t *testing.T) {
	authP := happyAuthProvider()
	called := false
	authP.sendOTPFn = func(_ context.Context, email string) error {
		called = true
		if email != "alice@example.com" {
			t.Errorf("email = %q", email)
		}
		return nil
	}
	h := newHandler(authP)
	body := `{"email":"alice@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.SendOTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !called {
		t.Error("SendEmailOTP not called")
	}
}

func TestSendOTP_MissingEmail(t *testing.T) {
	h := newHandler(happyAuthProvider())
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	h.SendOTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSendOTP_RateLimited(t *testing.T) {
	authP := happyAuthProvider()
	authP.sendOTPFn = func(_ context.Context, _ string) error {
		return output.ErrOTPRateLimited
	}
	h := newHandler(authP)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp", strings.NewReader(`{"email":"a@b.com"}`))
	rec := httptest.NewRecorder()

	h.SendOTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}

func TestVerifyOTP_Valid(t *testing.T) {
	h := newHandler(happyAuthProvider())
	body := `{"email":"alice@example.com","code":"123456"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.VerifyOTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var resp map[string]any
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["accessToken"] != "access" {
		t.Errorf("accessToken = %v, want %q", resp["accessToken"], "access")
	}
}

func TestVerifyOTP_InvalidCode(t *testing.T) {
	authP := happyAuthProvider()
	authP.verifyOTPFn = func(_ context.Context, _, _ string) (*domainauth.Session, error) {
		return nil, output.ErrOTPInvalid
	}
	h := newHandler(authP)
	body := `{"email":"alice@example.com","code":"wrong"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.VerifyOTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestVerifyOTP_MissingFields(t *testing.T) {
	h := newHandler(happyAuthProvider())
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify", strings.NewReader(`{"email":"a@b.com"}`))
	rec := httptest.NewRecorder()

	h.VerifyOTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestVerifyOTP_ProvisionsNewAccount(t *testing.T) {
	// fakeAccountRepo always returns Exists=true; this test exercises Finalize
	// path via a custom repo where Exists returns false.
	authP := happyAuthProvider()
	orgs := fakeOrgRepo{}
	created := false
	accts := &provisioningAccountRepo{createCalled: &created}
	verifyOTP := verifyotp.NewUseCase(authP, fakeAuthProvision(accts, orgs))
	signupUC := signup.NewUseCase(authP, fakeAuthProvision(accts, orgs))
	signinUC := signin.NewUseCase(authP, fakeAuthProvision(accts, orgs))
	listOrgs := listorganizations.NewUseCase(orgs)
	sendOTP := sendotp.NewUseCase(authP)
	h := authhandler.NewHandler(authP, signupUC, signinUC, listOrgs, sendOTP, verifyOTP)

	body := `{"email":"alice@example.com","code":"123456"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.VerifyOTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !created {
		t.Error("expected account to be provisioned for first-time OTP user")
	}
}

type provisioningAccountRepo struct {
	createCalled *bool
}

func (p *provisioningAccountRepo) Create(_ context.Context, _ domainauth.Account) error {
	*p.createCalled = true
	return nil
}
func (p *provisioningAccountRepo) Exists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (p *provisioningAccountRepo) GetEmailsByAccountIDs(_ context.Context, _ []string) (map[string]string, error) {
	return map[string]string{}, nil
}
