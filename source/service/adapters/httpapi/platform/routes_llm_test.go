package platform_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform"
	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/core/domain/auth"
)

// Routes registered on the org mux are dead unless RegisterRoutes also mounts
// their prefix; BYOK shipped to stage answering 404 for that reason.
func TestRegisterRoutes_llmRoutesReachOrganizationMiddleware(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	authProvider := &fakeAuthProvider{acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"}}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}

	mux := http.NewServeMux()
	platform.RegisterRoutes(
		mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{},
		projectspkg.NewHandler(), nil, ticketspkg.NewHandler(), nil, nil, nil,
		nil, nil, platform.NewOrganizationsHandler(nil, fakeOrgRepo{}),
		platform.NewProjectMembersHandler(), platform.NewRolesHandler(nil, nil),
		nil, nil, nil, nil, nil, nil, nil, middleware.Auth(authProvider), noopPerm, noopPerm, nil, nil, nil,
		platform.NewLLMCredentialsHandler(nil, nil, nil, nil), platform.NewLLMModelsHandler(nil, nil, nil),
	)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/v1/llm-credentials"},
		{http.MethodPost, "/v1/llm-credentials"},
		{http.MethodDelete, "/v1/llm-credentials/cred-1"},
		{http.MethodPost, "/v1/llm-credentials/cred-1/verify"},
		{http.MethodGet, "/v1/llm-models"},
		{http.MethodPut, "/v1/llm-models"},
		{http.MethodDelete, "/v1/llm-models"},
		{http.MethodGet, "/v1/organization-settings"},
		{http.MethodPatch, "/v1/organization-settings"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		// No X-Organization-Id: the org middleware answers 400. 404 means unmounted.
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: status = %d, want %d (org middleware); body=%q", tc.method, tc.path, rec.Code, http.StatusBadRequest, rec.Body.String())
		}
	}
}
