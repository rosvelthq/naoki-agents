package repositories_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/repositories"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/domain/auth"
	domaintemplate "naokiagents/service/core/domain/template"
	"naokiagents/service/core/ports/output"
)

var testAccount = &auth.Account{ID: "a-1", Email: "alice@example.com"}

func withAuth(req *http.Request) *http.Request {
	ctx := authctx.WithAccount(req.Context(), testAccount)
	ctx = authctx.WithOrganizationID(ctx, "org-1")
	return req.WithContext(ctx)
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return m
}

// mockTemplateRepo implements output.TemplateRepository.
type mockTemplateRepo struct {
	getFn func(ctx context.Context, packageID string) (*domaintemplate.Template, error)
}

func (m *mockTemplateRepo) Create(_ context.Context, _ domaintemplate.Template) (string, error) {
	return "", errors.New("not implemented")
}
func (m *mockTemplateRepo) GetByID(_ context.Context, _ string) (*domaintemplate.Template, error) {
	return nil, nil
}
func (m *mockTemplateRepo) GetLatestByPackageID(ctx context.Context, packageID string) (*domaintemplate.Template, error) {
	if m.getFn != nil {
		return m.getFn(ctx, packageID)
	}
	return nil, nil
}
func (m *mockTemplateRepo) GetByPackageIDAndVersion(_ context.Context, _ string, _ int) (*domaintemplate.Template, error) {
	return nil, nil
}
func (m *mockTemplateRepo) ListLatest(_ context.Context, _ domaintemplate.Stacks, _, _ int) ([]domaintemplate.Template, int, error) {
	return nil, 0, nil
}
func (m *mockTemplateRepo) ListVersions(_ context.Context, _ string) ([]domaintemplate.Template, error) {
	return nil, nil
}
func (m *mockTemplateRepo) Deprecate(_ context.Context, _ string) error {
	return nil
}

var _ output.TemplateRepository = (*mockTemplateRepo)(nil)

func body(s string) *strings.Reader { return strings.NewReader(s) }

// ---- tests ----

func TestInitialize_NoAuth(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"my-repo"
	}`))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestInitialize_MissingName(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_InvalidName(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"my repo"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_MissingTemplateID(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","name":"my-repo"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_ValidNameChars(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"my.repo-v2_backend"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code == http.StatusBadRequest {
		t.Errorf("status = %d, name should have passed validation", rec.Code)
	}
}

func TestInitialize_InvalidName_TrailingDot(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"myrepo."
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_InvalidName_LeadingDot(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":".myrepo"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_HostedNameWithinEffectiveMax(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	// org-1 = 5 chars, effective max = 100 - 5 - 2 = 93
	name := strings.Repeat("a", 93)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"template_id":"tmpl-1","name":"`+name+`"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code == http.StatusBadRequest {
		t.Errorf("status = %d, hosted name within effective max should pass validation", rec.Code)
	}
}

func TestInitialize_HostedNameExceedsEffectiveMax(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	// org-1 = 5 chars, effective max = 93, so 94 chars should fail
	name := strings.Repeat("a", 94)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"template_id":"tmpl-1","name":"`+name+`"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestInitialize_UserHostedNameUpTo100(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	// With installation_id the max is 100 (no org prefix)
	name := strings.Repeat("a", 100)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"`+name+`"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code == http.StatusBadRequest {
		t.Errorf("status = %d, user-hosted name at 100 chars should pass validation", rec.Code)
	}
}

func TestInitialize_InvalidName_ConsecutiveDots(t *testing.T) {
	h := repositories.NewHandler(nil, nil)
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", body(`{
		"installation_id":"inst-1","template_id":"tmpl-1","name":"my..repo"
	}`)))
	rec := httptest.NewRecorder()

	h.Initialize(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
