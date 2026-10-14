package platform_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/adapters/httpapi/platform"
	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	integrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	vcsusertokensvc "naokiagents/service/core/application/services/vcsusertoken"
	completesupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/complete"
	startsupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	"naokiagents/service/core/application/usecases/testutil"
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	deletelink "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

const testOrgID = "550e8400-e29b-41d4-a716-446655440000"

type missingThreadConversations struct {
	*testutil.MockConversationHistory
}

func (missingThreadConversations) GetThread(context.Context, conversations.GetThread) (conversations.Thread, error) {
	return conversations.Thread{}, conversations.ErrNotFound
}

func TestRegisterV2Routes_RestoreIsMounted(t *testing.T) {
	app := newTestApp(t)
	_ = di.AddScoped(app.Builder(), func(di.Resolver) (output.PermissionEnforcer, error) {
		return &testutil.MockPermissionEnforcer{}, nil
	})
	authProvider := &fakeAuthProvider{acct: &auth.Account{ID: "acc-1", Email: "test@example.com"}}
	threads := platform.NewThreadsV2Handler(missingThreadConversations{&testutil.MockConversationHistory{}}, nil, nil)
	mux := http.NewServeMux()
	platform.RegisterV2Routes(mux, app.Container(), fakeOrgRepo{}, threads, middleware.Auth(authProvider))

	req := httptest.NewRequest(http.MethodPost, "/v2/threads/0190a000-0000-7000-8000-000000000001/restore", strings.NewReader(`{"turnId":"0190a000-0000-7000-8000-0000000000b1"}`))
	req.Header.Set("Authorization", "Bearer good-token")
	req.Header.Set("X-Organization-Id", testOrgID)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"thread not found"}` {
		t.Fatalf("status = %d, body = %s; restore route did not reach the thread handler", rec.Code, rec.Body)
	}
}

func TestRegisterV2Routes_ForkSessionIsMounted(t *testing.T) {
	app := newTestApp(t)
	_ = di.AddScoped(app.Builder(), func(di.Resolver) (output.PermissionEnforcer, error) {
		return &testutil.MockPermissionEnforcer{}, nil
	})
	authProvider := &fakeAuthProvider{acct: &auth.Account{ID: "acc-1", Email: "test@example.com"}}
	threads := platform.NewThreadsV2Handler(missingThreadConversations{&testutil.MockConversationHistory{}}, nil, nil)
	mux := http.NewServeMux()
	platform.RegisterV2Routes(mux, app.Container(), fakeOrgRepo{}, threads, middleware.Auth(authProvider))

	req := httptest.NewRequest(http.MethodPost, "/v2/threads/0190a000-0000-7000-8000-000000000001/fork-session", strings.NewReader(`{"turnId":"0190a000-0000-7000-8000-0000000000b1"}`))
	req.Header.Set("Authorization", "Bearer good-token")
	req.Header.Set("X-Organization-Id", testOrgID)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"thread not found"}` {
		t.Fatalf("status = %d, body = %s; fork-session route did not reach the thread handler", rec.Code, rec.Body)
	}
}

func TestRegisterRoutes_supabaseOAuthStartReachesOrganizationMiddleware(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	authProvider := &fakeAuthProvider{acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"}}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	supabaseH := platform.NewSupabaseIntegrationsHandler(platform.SupabaseIntegrationsDeps{
		Start: &startsupabase.UseCase{}, Complete: &completesupabase.UseCase{},
	})

	mux := http.NewServeMux()
	platform.RegisterRoutes(
		mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{},
		projectspkg.NewHandler(), nil, ticketspkg.NewHandler(), nil, nil, nil,
		supabaseH, nil, platform.NewOrganizationsHandler(nil, fakeOrgRepo{}),
		platform.NewProjectMembersHandler(), platform.NewRolesHandler(nil, nil),
		nil, nil, nil, nil, nil, nil, nil, middleware.Auth(authProvider), noopPerm, noopPerm, nil, nil, nil, nil, nil,
	)

	req := httptest.NewRequest(http.MethodPost, "/v1/integrations/supabase/oauth/start", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%q", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestRegisterRoutes_noInstallationListRoutes(t *testing.T) {
	t.Parallel()
	h := newTestMux(t)

	methods := []string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
	}
	paths := []string{
		"/v1/projects/" + testOrgID + "/installations",
		"/v1/projects/" + testOrgID + "/installations/extra",
		"/v1/installations",
	}

	for _, path := range paths {
		for _, method := range methods {
			req := httptest.NewRequest(method, path, nil)
			req.Header.Set("Authorization", "Bearer good-token")
			req.Header.Set("X-Organization-Id", testOrgID)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s: status = %d, want %d", method, path, rec.Code, http.StatusNotFound)
			}
		}
	}
}

// TestRegisterRoutes_oauthRouting covers the plan-07 endpoints. The start
// endpoint is organization-scoped so it 400s without X-Organization-Id; the
// complete endpoint is auth-only because the workbench POSTs to it
// without an organization header (org is recovered from the signed state). The
// list endpoints live behind orgMw.
func TestRegisterRoutes_oauthRouting(t *testing.T) {
	t.Parallel()
	h := newTestMux(t)

	t.Run("oauth start requires org header", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/oauth/start", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("oauth start 200 with auth+org", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/oauth/start", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("oauth complete works without org header", func(t *testing.T) {
		t.Parallel()
		body := strings.NewReader(`{"code":"c","state":"oauth-token:acc-1"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/oauth/complete", body)
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("oauth complete rejects missing bearer", func(t *testing.T) {
		t.Parallel()
		body := strings.NewReader(`{"code":"c","state":"oauth-token:acc-1"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/oauth/complete", body)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("list user installations requires org", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/v1/integrations/github/user/installations", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("list user installations 200 with auth+org", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/v1/integrations/github/user/installations", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("list installation repositories works with org", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/v1/integrations/github/user/installations/42/repositories", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("create repository link requires org", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repository-links", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d (missing org)", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestRegisterRoutes_installRoutesRequireAuthNotOrg(t *testing.T) {
	t.Parallel()
	h := newTestMux(t)

	t.Run("install start401 without auth", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/install/start", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("install callback 401 without auth", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/v1/integrations/github/install/callback?state=x&installation_id=1", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("org routes still require X-Organization-Id", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d (missing org header)", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("install start 200 with auth only", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/install/start", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body=%q", rec.Code, http.StatusOK, rec.Body.String())
		}
	})

	t.Run("install callback 200 with auth only and valid state", func(t *testing.T) {
		t.Parallel()
		m := newTestMux(t)
		reqStart := httptest.NewRequest(http.MethodPost, "/v1/integrations/github/install/start", nil)
		reqStart.Header.Set("Authorization", "Bearer good-token")
		recStart := httptest.NewRecorder()
		m.ServeHTTP(recStart, reqStart)
		if recStart.Code != http.StatusOK {
			t.Fatalf("prerequisite start: status = %d", recStart.Code)
		}
		reqCb := httptest.NewRequest(http.MethodGet, "/v1/integrations/github/install/callback?state=test-state-token&installation_id=42", nil)
		reqCb.Header.Set("Authorization", "Bearer good-token")
		recCb := httptest.NewRecorder()
		m.ServeHTTP(recCb, reqCb)
		if recCb.Code != http.StatusOK {
			t.Fatalf("callback status = %d, want %d; body=%q", recCb.Code, http.StatusOK, recCb.Body.String())
		}
	})
}

// Test wiring

func newTestMux(t *testing.T, internalHandlers ...*platform.InternalOperationsHandler) http.Handler {
	t.Helper()
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	return newTestMuxWithProjectPerm(t, noopPerm, internalHandlers...)
}

// newTestMuxWithProjectPerm is newTestMux with the project-permission
// middleware supplied by the caller (org permissions stay open).
func newTestMuxWithProjectPerm(t *testing.T, prjPerm func(resource, action string) func(http.HandlerFunc) http.HandlerFunc, internalHandlers ...*platform.InternalOperationsHandler) http.Handler {
	t.Helper()
	app := newTestApp(t)
	authProvider := &fakeAuthProvider{
		acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"},
	}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	projectsH := projectspkg.NewHandler()
	ticketsH := ticketspkg.NewHandler()

	orgsH := platform.NewOrganizationsHandler(nil, fakeOrgRepo{})
	prjMembersH := platform.NewProjectMembersHandler()
	rolesH := platform.NewRolesHandler(nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}

	signer := &memSigner{}
	startUC := startinstall.NewUseCase(startinstall.Config{AppSlug: "test-app"}, signer)
	completeUC := completeinstall.NewUseCase(signer, fakeVCSAppClient{}, fakeVCSInstallRepo{})
	integrationsH := integrationspkg.NewHandler(startUC, completeUC, "")
	integrationsH.WithUserOAuth(newTestUserOAuthDeps())
	var internalH *platform.InternalOperationsHandler
	if len(internalHandlers) > 0 {
		internalH = internalHandlers[0]
	}

	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{}, projectsH, nil, ticketsH, nil, nil, integrationsH, nil, nil, orgsH, prjMembersH, rolesH, nil, nil, nil, nil, nil, nil, nil,
		middleware.Auth(authProvider),
		noopPerm, prjPerm, internalH, nil, nil, nil, nil,
	)
	return mux
}

func TestRegisterRoutes_evaluateRepositoryLinkRequiresProjectUpdate(t *testing.T) {
	t.Parallel()
	type grant struct{ resource, action string }
	var mu sync.Mutex
	var asked []grant
	denyPrjPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(http.HandlerFunc) http.HandlerFunc {
			return func(w http.ResponseWriter, _ *http.Request) {
				mu.Lock()
				asked = append(asked, grant{resource, action})
				mu.Unlock()
				w.WriteHeader(http.StatusForbidden)
			}
		}
	}
	h := newTestMuxWithProjectPerm(t, denyPrjPerm)

	req := httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repository-links/link-1/evaluate", nil)
	req.Header.Set("Authorization", "Bearer good-token")
	req.Header.Set("X-Organization-Id", testOrgID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != (grant{"project", "update"}) {
		t.Fatalf("permission checks = %v, want [{project update}]", asked)
	}
}

func TestRegisterRoutes_internalOperations(t *testing.T) {
	t.Parallel()
	reloaded := false
	internalH := platform.NewInternalOperationsHandler(
		platform.InternalReloadFunc(func(context.Context) error {
			reloaded = true
			return nil
		}),
		"secret",
	)
	h := newTestMux(t, internalH)

	reloadRequest := httptest.NewRequest(http.MethodPost, "/internal/appvars/reload", nil)
	reloadRequest.Header.Set("X-Appvars-Reload-Secret", "secret")
	reloadResponse := httptest.NewRecorder()
	h.ServeHTTP(reloadResponse, reloadRequest)
	if reloadResponse.Code != http.StatusNoContent || !reloaded {
		t.Fatalf("reload status=%d called=%v", reloadResponse.Code, reloaded)
	}

	internalH.WithProposals(proposalListerFunc(func(context.Context) ([]memory.PlatformProposal, error) { return nil, nil }))
	proposalsRequest := httptest.NewRequest(http.MethodGet, "/internal/memory/proposals", nil)
	proposalsRequest.Header.Set("X-Appvars-Reload-Secret", "secret")
	proposalsResponse := httptest.NewRecorder()
	h.ServeHTTP(proposalsResponse, proposalsRequest)
	if proposalsResponse.Code != http.StatusOK || !strings.Contains(proposalsResponse.Body.String(), `"proposals":[]`) {
		t.Fatalf("proposals status=%d body=%s", proposalsResponse.Code, proposalsResponse.Body)
	}
}

type proposalListerFunc func(context.Context) ([]memory.PlatformProposal, error)

func (f proposalListerFunc) ListProposals(ctx context.Context) ([]memory.PlatformProposal, error) {
	return f(ctx)
}

func newTestApp(t *testing.T) *testorgscope.Factory {
	t.Helper()
	app := testorgscope.New()
	oauth := newTestOAuthMocks()
	tokens := vcsusertokensvc.NewService(oauth.idents, oauth.userClient)
	c := app.Builder()
	di.AddScoped(c, func(_ di.Resolver) (*listinstallations.UseCase, error) {
		return listinstallations.NewUseCase(tokens, oauth.userClient), nil
	})
	di.AddScoped(c, func(_ di.Resolver) (*listforinstallation.UseCase, error) {
		return listforinstallation.NewUseCase(tokens, oauth.userClient), nil
	})
	di.AddScoped(c, func(r di.Resolver) (*createlink.UseCase, error) {
		return createlink.NewUseCase(
			tokens, oauth.userClient, oauth.insts, oauth.projs, oauth.repos, oauth.links,
			newNoopTxManager(), noopJobDispatch{}, broadcastutil.NoopBroadcast, &testutil.MockEntitlementsService{},
			&testutil.MockNaokifileRepository{},
		), nil
	})
	di.AddScoped(c, func(r di.Resolver) (*deletelink.UseCase, error) {
		return deletelink.NewUseCase(oauth.projs, oauth.links, broadcastutil.NoopBroadcast), nil
	})
	di.AddScoped(c, func(r di.Resolver) (*listrepolinks.UseCase, error) {
		return listrepolinks.NewUseCase(oauth.projs, oauth.links, oauth.insts, &testutil.MockNaokifileRepository{}), nil
	})
	return app
}

type testOAuthMocks struct {
	userClient *testutil.MockVCSUserOAuthClient
	idents     *testutil.MockVCSUserIdentityRepository
	insts      *testutil.MockVCSInstallationRepository
	projs      *testutil.MockProjectRepository
	repos      *testutil.MockVCSRepositoryRepository
	links      *testutil.MockVCSRepositoryLinkRepository
}

func newTestOAuthMocks() testOAuthMocks {
	userClient := &testutil.MockVCSUserOAuthClient{
		AuthorizeURLFn: func(state string) string { return "https://github.example/authorize?state=" + state },
		ExchangeCodeFn: func(context.Context, string) (*output.OAuthTokenResult, error) {
			return &output.OAuthTokenResult{AccessToken: "u-tok", ProviderUserID: 1, Login: "octocat"}, nil
		},
		ListUserInstallationsFn: func(context.Context, string) ([]vcs.Installation, error) {
			return []vcs.Installation{{Provider: vcs.ProviderGitHub, InstallationRID: "42", AccountLogin: "octo", AccountType: vcs.AccountTypeUser, Status: vcs.InstallationStatusActive}}, nil
		},
		ListInstallationRepositoriesFn: func(context.Context, string, string) ([]vcs.InstallationRepo, error) {
			return []vcs.InstallationRepo{{RepoID: 7, FullName: "octo/one", Admin: true}}, nil
		},
	}
	idents := &testutil.MockVCSUserIdentityRepository{
		UpsertFn: func(context.Context, vcs.UserIdentity) (string, error) { return "ident-1", nil },
		GetByAccountFn: func(context.Context, string, vcs.ProviderKind) (*vcs.UserIdentity, error) {
			return &vcs.UserIdentity{AccountID: "acc-1", AccessToken: "u-tok"}, nil
		},
	}
	insts := &testutil.MockVCSInstallationRepository{
		GetByInstallationRIDFn: func(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
			return &vcs.Installation{ID: "inst-row-1", Provider: vcs.ProviderGitHub, InstallationRID: "42"}, nil
		},
	}
	projs := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, projectID string) (*project.Project, error) {
			return &project.Project{ID: projectID, OrganizationID: testOrgID}, nil
		},
	}
	repos := &testutil.MockVCSRepositoryRepository{
		UpsertFn: func(_ context.Context, r vcs.Repository) (*vcs.Repository, error) {
			out := r
			out.ID = "repo-1"
			return &out, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		CreateFn:                       func(context.Context, vcs.RepositoryLink) (string, error) { return "link-1", nil },
		ListByProjectFn:                func(context.Context, string) ([]vcs.RepositoryLink, error) { return nil, nil },
		ListByProjectWithRepoFn:        func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) { return nil, nil },
		ExistsByProjectAndRepositoryFn: func(context.Context, string, string) (bool, error) { return false, nil },
	}
	return testOAuthMocks{userClient: userClient, idents: idents, insts: insts, projs: projs, repos: repos, links: links}
}

// newTestUserOAuthDeps wires plan-07 handler deps (start/complete only).
func newTestUserOAuthDeps() integrationspkg.UserOAuthDeps {
	oauthSigner := &testutil.MockOAuthStateSigner{
		SignFn: func(_ context.Context, p output.OAuthStatePayload) (string, error) {
			return "oauth-token:" + p.UserID, nil
		},
		VerifyFn: func(_ context.Context, tok string) (*output.OAuthStatePayload, error) {
			if tok == "" {
				return nil, errors.New("empty")
			}
			return &output.OAuthStatePayload{UserID: "acc-1", OrganizationID: testOrgID, Nonce: "n", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
	}
	oauth := newTestOAuthMocks()
	userClient := oauth.userClient
	return integrationspkg.UserOAuthDeps{
		Start:                    startoauth.NewUseCase(userClient, oauthSigner),
		Complete:                 completeoauth.NewUseCase(oauthSigner, userClient, oauth.idents),
		OAuthCallbackRedirectURL: "http://localhost:5173/integrations/github/oauth/callback",
	}
}

type fakeAuthProvider struct {
	acct *auth.Account
}

func (f *fakeAuthProvider) Signup(context.Context, auth.Credentials) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) Login(context.Context, auth.Credentials) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) RefreshToken(context.Context, string) (*auth.Session, error) {
	return nil, nil
}
func (f *fakeAuthProvider) Logout(context.Context, string) error { return nil }
func (f *fakeAuthProvider) ValidateToken(_ context.Context, token string) (*auth.Account, error) {
	if token == "good-token" {
		return f.acct, nil
	}
	return nil, errors.New("invalid token")
}
func (f *fakeAuthProvider) SendEmailOTP(context.Context, string) error { return nil }
func (f *fakeAuthProvider) VerifyEmailOTP(context.Context, string, string) (*auth.Session, error) {
	return nil, nil
}

type fakeOrgRepo struct{}

func (fakeOrgRepo) Create(context.Context, organization.Organization) (string, error) {
	return "", nil
}
func (fakeOrgRepo) AddMember(context.Context, string, string) error { return nil }
func (fakeOrgRepo) IsMember(context.Context, string, string) (bool, error) {
	return true, nil
}
func (fakeOrgRepo) ListByAccount(context.Context, string) ([]organization.OrganizationWithMembership, error) {
	return nil, nil
}
func (fakeOrgRepo) GetByID(_ context.Context, id string) (*organization.Organization, error) {
	return &organization.Organization{ID: id, Name: "Test Org"}, nil
}
func (fakeOrgRepo) Update(context.Context, organization.Organization) error { return nil }
func (fakeOrgRepo) Delete(context.Context, string) error                    { return nil }
func (fakeOrgRepo) HasActiveProjects(context.Context, string) (bool, error) { return false, nil }
func (fakeOrgRepo) ListMembers(context.Context, string) ([]organization.Member, error) {
	return nil, nil
}
func (fakeOrgRepo) GetMember(context.Context, string, string) (*organization.Member, error) {
	return &organization.Member{ID: "mem-1", AccountID: "acc-1", OrganizationID: testOrgID, IsOrganizationOwner: true}, nil
}
func (fakeOrgRepo) UpdateMember(context.Context, organization.Member) error { return nil }
func (fakeOrgRepo) RemoveMember(context.Context, string, string) error      { return nil }
func (fakeOrgRepo) CountOwners(context.Context, string) (int, error)        { return 1, nil }
func (fakeOrgRepo) GetOrganizationIDByToken(context.Context, string) (string, error) {
	return "", nil
}
func (fakeOrgRepo) CountActiveMembers(context.Context, string) (int64, error) { return 0, nil }

type memSigner struct {
	payload *output.InstallStatePayload
}

func (m *memSigner) Sign(_ context.Context, payload output.InstallStatePayload) (string, error) {
	p := payload
	m.payload = &p
	return "test-state-token", nil
}

func (m *memSigner) Verify(_ context.Context, token string) (*output.InstallStatePayload, error) {
	if token != "test-state-token" || m.payload == nil {
		return nil, errors.New("invalid state")
	}
	return m.payload, nil
}

type fakeVCSAppClient struct{}

func (fakeVCSAppClient) GetInstallation(_ context.Context, externalID string) (*vcs.Installation, error) {
	return &vcs.Installation{
		Provider:        vcs.ProviderGitHub,
		InstallationRID: externalID,
		AccountRID:      1,
		AccountLogin:    "octocat",
		AccountType:     vcs.AccountTypeUser,
		Status:          vcs.InstallationStatusActive,
		CreatedAt:       time.Unix(1, 0).UTC(),
		UpdatedAt:       time.Unix(1, 0).UTC(),
	}, nil
}

type fakeVCSInstallRepo struct{}

func (fakeVCSInstallRepo) Upsert(context.Context, vcs.Installation) (string, error) {
	return "inst-row-1", nil
}
func (fakeVCSInstallRepo) GetByInstallationRID(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
	return nil, nil
}
func (fakeVCSInstallRepo) GetByID(context.Context, string) (*vcs.Installation, error) {
	return nil, nil
}
func (fakeVCSInstallRepo) Remove(context.Context, string) error { return nil }

// Satisfy static checks if the interface grows.
var (
	_ output.AuthProvider              = (*fakeAuthProvider)(nil)
	_ output.OrganizationRepository    = (*fakeOrgRepo)(nil)
	_ output.InstallStateSigner        = (*memSigner)(nil)
	_ output.VCSAppClient              = (*fakeVCSAppClient)(nil)
	_ output.VCSInstallationRepository = (*fakeVCSInstallRepo)(nil)
)

type noopTx struct{}

func (noopTx) Commit() error   { return nil }
func (noopTx) Rollback() error { return nil }

type noopTxManager struct{}

func (noopTxManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	return ctx, noopTx{}, nil
}

func newNoopTxManager() output.TxManager { return noopTxManager{} }

type noopJobDispatch struct{}

func (noopJobDispatch) Enqueue(_ context.Context, _ ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	return []job.Job{{ID: "noop-job"}}, nil
}

// newTestMuxWithChat wires a real ChatHandler (with nil use cases) so that
// routing tests can verify auth/org middleware behaviour on chat routes.
// Nil use cases are safe here because the middleware rejects unauthenticated or
// org-missing requests before the handler methods are ever invoked.
func newTestMuxWithChat(t *testing.T) http.Handler {
	t.Helper()
	app := testorgscope.New()
	authProvider := &fakeAuthProvider{
		acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"},
	}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	projectsH := projectspkg.NewHandler()
	ticketsH := ticketspkg.NewHandler()
	orgsH := platform.NewOrganizationsHandler(nil, fakeOrgRepo{})
	prjMembersH := platform.NewProjectMembersHandler()
	rolesH := platform.NewRolesHandler(nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	chatH := platform.NewChatHandler()

	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{}, projectsH, nil, ticketsH, nil, nil, nil, nil, nil, orgsH, prjMembersH, rolesH, nil, chatH, nil, nil, nil, nil, nil,
		middleware.Auth(authProvider),
		noopPerm, noopPerm, nil, nil, nil, nil, nil,
	)
	return mux
}

func TestRegisterRoutes_chat(t *testing.T) {
	t.Parallel()

	t.Run("chat routes 404 when handler is nil", func(t *testing.T) {
		t.Parallel()
		h := newTestMux(t) // chatH == nil

		endpoints := []string{
			"/v1/chat/conversations",
			"/v1/chat/conversations/some-id",
			"/v1/chat/conversations/some-id/messages",
			"/v1/chat/conversations/some-id/messages/msg-id",
		}
		for _, path := range endpoints {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer good-token")
			req.Header.Set("X-Organization-Id", testOrgID)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %s with nil chatH: status = %d, want 404", path, rec.Code)
			}
		}
	})

	t.Run("chat routes 401 without auth token", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithChat(t)

		req := httptest.NewRequest(http.MethodGet, "/v1/chat/conversations", nil)
		req.Header.Set("X-Organization-Id", testOrgID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET /v1/chat/conversations without auth: status = %d, want 401", rec.Code)
		}
	})

	t.Run("chat routes 400 without X-Organization-Id", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithChat(t)

		req := httptest.NewRequest(http.MethodGet, "/v1/chat/conversations", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET /v1/chat/conversations without org header: status = %d, want 400", rec.Code)
		}
	})

	t.Run("send route 400 without X-Organization-Id", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithChat(t)

		req := httptest.NewRequest(http.MethodPost, "/v1/chat/conversations/conv-1/messages",
			strings.NewReader(`{"content":"hi"}`))
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST send without org header: status = %d, want 400", rec.Code)
		}
	})
}

func newTestMuxWithRepositories(t *testing.T) http.Handler {
	t.Helper()
	app := testorgscope.New()
	authProvider := &fakeAuthProvider{
		acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"},
	}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	projectsH := projectspkg.NewHandler()
	ticketsH := ticketspkg.NewHandler()
	orgsH := platform.NewOrganizationsHandler(nil, fakeOrgRepo{})
	prjMembersH := platform.NewProjectMembersHandler()
	rolesH := platform.NewRolesHandler(nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	repositoriesH := platform.NewRepositoriesHandler(&testutil.MockTemplateRepository{}, false)

	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{}, projectsH, nil, ticketsH, nil, nil, nil, nil, repositoriesH, orgsH, prjMembersH, rolesH, nil, nil, nil, nil, nil, nil, nil,
		middleware.Auth(authProvider),
		noopPerm, noopPerm, nil, nil, nil, nil, nil,
	)
	return mux
}

func TestRegisterRoutes_templateMarketplace(t *testing.T) {
	t.Parallel()

	t.Run("template list and versions return 200", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithRepositories(t)

		// List returns 200 with empty results.
		req := httptest.NewRequest(http.MethodGet, "/v1/templates", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET /v1/templates: status = %d, want %d", rec.Code, http.StatusOK)
		}

		// Versions returns 200 with empty array even when the package
		// doesn't exist (the handler only returns an error on DB failure).
		req2 := httptest.NewRequest(http.MethodGet, "/v1/templates/my-pkg/versions", nil)
		req2.Header.Set("Authorization", "Bearer good-token")
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Errorf("GET /v1/templates/my-pkg/versions: status = %d, want %d", rec2.Code, http.StatusOK)
		}

		// Single-template GET returns 404 when the mock returns nil — but
		// the route is registered (the handler, not the router, sends 404).
		req3 := httptest.NewRequest(http.MethodGet, "/v1/templates/my-pkg", nil)
		req3.Header.Set("Authorization", "Bearer good-token")
		rec3 := httptest.NewRecorder()
		h.ServeHTTP(rec3, req3)
		if rec3.Code != http.StatusNotFound {
			t.Errorf("GET /v1/templates/my-pkg: status = %d, want %d (handler 404)", rec3.Code, http.StatusNotFound)
		}
	})

	t.Run("template routes 401 without auth", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithRepositories(t)

		req := httptest.NewRequest(http.MethodGet, "/v1/templates", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("template routes 404 when handler is nil", func(t *testing.T) {
		t.Parallel()
		h := newTestMux(t)

		req := httptest.NewRequest(http.MethodGet, "/v1/templates", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestRegisterRoutes_repositoryCreation(t *testing.T) {
	t.Parallel()

	t.Run("repo creation 404 when handler is nil", func(t *testing.T) {
		t.Parallel()
		h := newTestMux(t)

		req := httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("repo creation 404 when InitializeRepositoryEnabled is false", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithRepositories(t) // handler wired but initializeRepository is nil

		req := httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repositories/initialize", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestRegisterRoutes_billing(t *testing.T) {
	t.Parallel()

	t.Run("billing routes 404 when handler is nil", func(t *testing.T) {
		t.Parallel()
		h := newTestMux(t)
		for _, path := range []string{"/v1/billing/plans", "/v1/billing/entitlements", "/v1/billing/subscription"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer good-token")
			req.Header.Set("X-Organization-Id", testOrgID)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %s with nil billingH: status = %d, want 404", path, rec.Code)
			}
		}
		for _, tc := range []struct{ method, path string }{
			{http.MethodPost, "/v1/billing/checkout"},
			{http.MethodPost, "/v1/billing/portal"},
			{http.MethodPost, "/v1/webhooks/stripe"},
		} {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer good-token")
			req.Header.Set("X-Organization-Id", testOrgID)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s with nil billingH: status = %d, want 404", tc.method, tc.path, rec.Code)
			}
		}
	})

	t.Run("plans 401 without auth", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithBilling(t)
		req := httptest.NewRequest(http.MethodGet, "/v1/billing/plans", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("entitlements 400 without X-Organization-Id", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithBilling(t)
		req := httptest.NewRequest(http.MethodGet, "/v1/billing/entitlements", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("webhook 401 without stripe signature", func(t *testing.T) {
		t.Parallel()
		h := newTestMuxWithBilling(t)
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func newTestMuxWithBilling(t *testing.T) http.Handler {
	t.Helper()
	app := newTestApp(t)
	authProvider := &fakeAuthProvider{
		acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"},
	}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	projectsH := projectspkg.NewHandler()
	ticketsH := ticketspkg.NewHandler()
	orgsH := platform.NewOrganizationsHandler(nil, fakeOrgRepo{})
	prjMembersH := platform.NewProjectMembersHandler()
	rolesH := platform.NewRolesHandler(nil, nil)
	noopPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	billingH := platform.NewBillingHandler(nil, nil, nil, "whsec_test")
	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{}, projectsH, nil, ticketsH, nil, nil, nil, nil, nil, orgsH, prjMembersH, rolesH, nil, nil, nil, nil, nil, nil, billingH,
		middleware.Auth(authProvider),
		noopPerm, noopPerm, nil, nil, nil, nil, nil,
	)
	return mux
}
