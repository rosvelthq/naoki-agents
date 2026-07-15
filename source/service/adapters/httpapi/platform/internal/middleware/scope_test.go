package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/infrastructure/di"
)

func TestScope_CreatesAndClosesAroundHandler(t *testing.T) {
	t.Parallel()
	c := di.NewBuilder().Build()
	var sawScope bool
	h := middleware.Scope(c)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := requestscope.Get(r.Context())
		if err != nil {
			t.Fatalf("requestscope.Get: %v", err)
		}
		sawScope = s != nil
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !sawScope {
		t.Fatal("expected scope bound during handler")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestScope_AlreadySetFails(t *testing.T) {
	t.Parallel()
	b := di.NewBuilder()
	c := b.Build()
	inner := middleware.Scope(c)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	// Outer Scope binds first; inner Scope should fail ErrAlreadySet → 500.
	outer := middleware.Scope(c)(inner)

	rec := httptest.NewRecorder()
	outer.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}
