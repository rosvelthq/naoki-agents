package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
)

func TestRequireOwner_AllowsOwner(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		isOwnerFn: func(_ context.Context, accountID, organizationID string) (bool, error) {
			return accountID == "a-1" && organizationID == "o-1", nil
		},
	}
	nextCalled := false
	handler := middleware.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodGet, "/v1/billing/subscription", enforcer))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !nextCalled {
		t.Fatal("next handler was not called")
	}
}

func TestRequireOwner_ForbiddenForMember(t *testing.T) {
	enforcer := &fakePermissionEnforcer{
		isOwnerFn: func(context.Context, string, string) (bool, error) { return false, nil },
	}
	handler := middleware.RequireOwner(func(http.ResponseWriter, *http.Request) {
		t.Error("next handler should not be called")
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, orgRequest(http.MethodGet, "/v1/billing/subscription", enforcer))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}
