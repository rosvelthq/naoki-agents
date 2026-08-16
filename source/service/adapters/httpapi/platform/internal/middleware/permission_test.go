package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type fakePermissionEnforcer struct {
	canFn          func(ctx context.Context, accountID, organizationID, resource, action string) error
	canInProjectFn func(ctx context.Context, accountID, projectID, resource, action string) error
	isOwnerFn      func(ctx context.Context, accountID, organizationID string) (bool, error)
}

func (f *fakePermissionEnforcer) Can(ctx context.Context, accountID, organizationID, resource, action string) error {
	if f.canFn != nil {
		return f.canFn(ctx, accountID, organizationID, resource, action)
	}
	return nil
}

func (f *fakePermissionEnforcer) CanInProject(ctx context.Context, accountID, projectID, resource, action string) error {
	if f.canInProjectFn != nil {
		return f.canInProjectFn(ctx, accountID, projectID, resource, action)
	}
	return nil
}

func (f *fakePermissionEnforcer) IsOwner(ctx context.Context, accountID, organizationID string) (bool, error) {
	if f.isOwnerFn != nil {
		return f.isOwnerFn(ctx, accountID, organizationID)
	}
	return false, nil
}

func orgRequest(method, path string, enforcer output.PermissionEnforcer) *http.Request {
	f := testorgscope.New()
	if enforcer != nil {
		di.AddScoped(f.Builder(), func(_ di.Resolver) (output.PermissionEnforcer, error) {
			return enforcer, nil
		})
	}
	req := httptest.NewRequest(method, path, nil)
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: "a-1"})
	ctx = f.BindOrg(ctx, "o-1")
	return req.WithContext(ctx)
}

func projectRequest(method, path, projectID string, enforcer output.PermissionEnforcer) *http.Request {
	req := orgRequest(method, path, enforcer)
	req.SetPathValue("projectId", projectID)
	return req
}

func TestRequirePermission_Allowed(t *testing.T) {
	var called bool
	enforcer := &fakePermissionEnforcer{
		canFn: func(_ context.Context, accountID, orgID, resource, action string) error {
			called = true
			if accountID != "a-1" || orgID != "o-1" || resource != "projects" || action != "read" {
				t.Errorf("Can(%q, %q, %q, %q)", accountID, orgID, resource, action)
			}
			return nil
		},
	}

	nextCalled := false
	handler := middleware.RequirePermission("projects", "read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodGet, "/v1/projects", enforcer))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !called {
		t.Error("enforcer.Can was not called")
	}
	if !nextCalled {
		t.Error("next handler was not called")
	}
}

func TestRequirePermission_MissingAccount(t *testing.T) {
	handler := middleware.RequirePermission("projects", "read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
	req = req.WithContext(testorgscope.New().BindOrg(req.Context(), "o-1"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	assertErrorBody(t, rec, "missing account context")
}

func TestRequirePermission_MissingOrganization(t *testing.T) {
	handler := middleware.RequirePermission("projects", "read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
	req = req.WithContext(authctx.WithAccount(req.Context(), &auth.Account{ID: "a-1"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	assertErrorBody(t, rec, "missing organization context")
}

func TestRequirePermission_Forbidden(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		canFn: func(context.Context, string, string, string, string) error {
			return output.ErrForbidden
		},
	}
	handler := middleware.RequirePermission("projects", "read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodGet, "/v1/projects", enforcer))

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	assertErrorBody(t, rec, "forbidden")
}

func TestRequirePermission_InternalError(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		canFn: func(context.Context, string, string, string, string) error {
			return errors.New("database unavailable")
		},
	}
	handler := middleware.RequirePermission("projects", "read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodGet, "/v1/projects", enforcer))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorBody(t, rec, "internal server error")
}

func TestRequireProjectPermission_Allowed(t *testing.T) {
	var called bool
	enforcer := &fakePermissionEnforcer{
		canInProjectFn: func(_ context.Context, accountID, projectID, resource, action string) error {
			called = true
			if accountID != "a-1" || projectID != "p-1" || resource != "tickets" || action != "create" {
				t.Errorf("CanInProject(%q, %q, %q, %q)", accountID, projectID, resource, action)
			}
			return nil
		},
	}

	nextCalled := false
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, projectRequest(http.MethodPost, "/v1/projects/p-1/tickets", "p-1", enforcer))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !called {
		t.Error("enforcer.CanInProject was not called")
	}
	if !nextCalled {
		t.Error("next handler was not called")
	}
}

func TestRequireProjectPermission_MissingAccount(t *testing.T) {
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/projects/p-1/tickets", nil)
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	assertErrorBody(t, rec, "missing account context")
}

func TestRequireProjectPermission_MissingProjectID(t *testing.T) {
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodPost, "/v1/projects/tickets", nil))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	assertErrorBody(t, rec, "missing project id")
}

func TestRequireProjectPermission_ProjectNotFound(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		canInProjectFn: func(context.Context, string, string, string, string) error {
			return output.ErrProjectNotFound
		},
	}
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, projectRequest(http.MethodPost, "/v1/projects/missing/tickets", "missing", enforcer))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	assertErrorBody(t, rec, "project not found: missing")
}

func TestRequireProjectPermission_Forbidden(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		canInProjectFn: func(context.Context, string, string, string, string) error {
			return output.ErrForbidden
		},
	}
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, projectRequest(http.MethodPost, "/v1/projects/p-1/tickets", "p-1", enforcer))

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	assertErrorBody(t, rec, "forbidden")
}

func TestRequireProjectPermission_InternalError(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		canInProjectFn: func(context.Context, string, string, string, string) error {
			return errors.New("database unavailable")
		},
	}
	handler := middleware.RequireProjectPermission("tickets", "create")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, projectRequest(http.MethodPost, "/v1/projects/p-1/tickets", "p-1", enforcer))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	assertErrorBody(t, rec, "internal server error")
}
