package projects_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/projects"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
	"naokiagents/service/core/application/usecases/testutil"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

var testAccount = &domainauth.Account{ID: "a-1", Email: "alice@example.com"}

func withAuth(req *http.Request) *http.Request {
	ctx := authctx.WithAccount(req.Context(), testAccount)
	ctx = authctx.WithOrganizationID(ctx, "org-1")
	return req.WithContext(ctx)
}

func projOK() *testutil.MockProjectRepository {
	return &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) { return "p-1", nil },
		GetByIDFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project", BaseBranch: "main"}, nil
		},
		ListFn: func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{Name: "proj-a", Repositories: 2}}, 1, nil
		},
		DeleteFn:             func(_ context.Context, _, _ string) error { return nil },
		AddRepositoriesFn:    func(_ context.Context, _ []project.Repository) error { return nil },
		ListRepositoriesFn:   func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) { return nil, 0, nil },
		RemoveRepositoriesFn: func(_ context.Context, _ string, _ []string) error { return nil },
		UpsertDirectivesFn:   func(_ context.Context, _ []project.Directive) error { return nil },
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
			return nil, 0, nil
		},
		RemoveDirectiveFn: func(_ context.Context, _, _ string) error { return nil },
	}
}

func newHandler(projs *testutil.MockProjectRepository) *projects.Handler {
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "tracker-1", nil
		},
	}
	return projects.NewHandler(
		createproject.NewUseCase(projs, trackers),
		listprojects.NewUseCase(projs),
		getproject.NewUseCase(projs),
		deleteproject.NewUseCase(projs),
		addrepositories.NewUseCase(projs),
		listrepositories.NewUseCase(projs),
		removerepositories.NewUseCase(projs),
		adddirectives.NewUseCase(projs),
		listdirectives.NewUseCase(projs),
		removedirectives.NewUseCase(projs),
	)
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return m
}

// ---------------------------------------------------------------------------
// CreateProject
// ---------------------------------------------------------------------------

func TestCreateProject_Valid(t *testing.T) {
	h := newHandler(projOK())
	body := `{"name":"my-project","baseBranch":"develop"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
	rec := httptest.NewRecorder()

	h.CreateProject(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	resp := decodeJSON(t, rec)
	if resp["name"] != "my-project" {
		t.Errorf("name = %v, want %q", resp["name"], "my-project")
	}
	if resp["baseBranch"] != "develop" {
		t.Errorf("baseBranch = %v, want %q", resp["baseBranch"], "develop")
	}
}

func TestCreateProject_DefaultBaseBranch(t *testing.T) {
	h := newHandler(projOK())
	body := `{"name":"my-project"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
	rec := httptest.NewRecorder()

	h.CreateProject(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	resp := decodeJSON(t, rec)
	if resp["baseBranch"] != "main" {
		t.Errorf("baseBranch = %v, want %q", resp["baseBranch"], "main")
	}
}

func TestCreateProject_MissingName(t *testing.T) {
	h := newHandler(projOK())
	body := `{"baseBranch":"main"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
	rec := httptest.NewRecorder()

	h.CreateProject(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestCreateProject_UseCaseError(t *testing.T) {
	projs := projOK()
	projs.CreateFn = func(_ context.Context, _ project.Project) (string, error) {
		return "", errors.New("duplicate")
	}
	h := newHandler(projs)
	body := `{"name":"my-project"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
	rec := httptest.NewRecorder()

	h.CreateProject(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// ListProjects
// ---------------------------------------------------------------------------

func TestListProjects_Success(t *testing.T) {
	h := newHandler(projOK())
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects", nil))
	rec := httptest.NewRecorder()

	h.ListProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	resp := decodeJSON(t, rec)
	ps, ok := resp["items"].([]any)
	if !ok || len(ps) != 1 {
		t.Fatalf("items count = %v, want 1", resp["items"])
	}
}

func TestListProjects_Empty(t *testing.T) {
	projs := projOK()
	projs.ListFn = func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
		return []project.Summary{}, 0, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects", nil))
	rec := httptest.NewRecorder()

	h.ListProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListProjects_Error(t *testing.T) {
	projs := projOK()
	projs.ListFn = func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
		return nil, 0, errors.New("db error")
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects", nil))
	rec := httptest.NewRecorder()

	h.ListProjects(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// ---------------------------------------------------------------------------
// GetProject
// ---------------------------------------------------------------------------

func TestGetProject_Success(t *testing.T) {
	projs := projOK()
	projs.ListRepositoriesFn = func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
		return []project.Repository{{LocalPath: "/repo"}}, 1, nil
	}
	projs.ListDirectivesFn = func(_ context.Context, _ string, _ *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
		return []project.Directive{}, 0, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.GetProject(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	resp := decodeJSON(t, rec)
	if resp["name"] != "my-project" {
		t.Errorf("name = %v, want %q", resp["name"], "my-project")
	}
}

func TestGetProject_NotFound(t *testing.T) {
	projs := projOK()
	projs.GetByIDFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/missing", nil))
	req.SetPathValue("projectId", "missing")
	rec := httptest.NewRecorder()

	h.GetProject(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// ---------------------------------------------------------------------------
// DeleteProject
// ---------------------------------------------------------------------------

func TestDeleteProject_Success(t *testing.T) {
	h := newHandler(projOK())
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/p-1", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.DeleteProject(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestDeleteProject_NotFound(t *testing.T) {
	projs := projOK()
	projs.DeleteFn = func(_ context.Context, _, _ string) error { return errors.New("not found") }
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/missing", nil))
	req.SetPathValue("projectId", "missing")
	rec := httptest.NewRecorder()

	h.DeleteProject(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// ---------------------------------------------------------------------------
// AddRepositories
// ---------------------------------------------------------------------------

func TestAddRepositories_Valid(t *testing.T) {
	h := newHandler(projOK())
	body := `{"repositories":[{"ref":"git@github.com:org/repo.git"},{"ref":"/local/path"}]}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/p-1/repositories", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.AddRepositories(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestAddRepositories_UseCaseError(t *testing.T) {
	projs := projOK()
	projs.AddRepositoriesFn = func(_ context.Context, _ []project.Repository) error {
		return errors.New("duplicate")
	}
	h := newHandler(projs)
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/p-1/repositories", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.AddRepositories(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// ListRepositories
// ---------------------------------------------------------------------------

func TestListRepositories_Success(t *testing.T) {
	projs := projOK()
	projs.ListRepositoriesFn = func(_ context.Context, _ string, _, _ int) ([]project.Repository, int, error) {
		return []project.Repository{{LocalPath: "/repo"}}, 1, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1/repositories", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.ListRepositories(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListRepositories_Error(t *testing.T) {
	projs := projOK()
	projs.GetByIDFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, errors.New("db error")
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1/repositories", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.ListRepositories(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// ---------------------------------------------------------------------------
// RemoveRepositories
// ---------------------------------------------------------------------------

func TestRemoveRepositories_Valid(t *testing.T) {
	h := newHandler(projOK())
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/p-1/repositories", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.RemoveRepositories(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRemoveRepositories_Error(t *testing.T) {
	projs := projOK()
	projs.RemoveRepositoriesFn = func(_ context.Context, _ string, _ []string) error {
		return errors.New("not found")
	}
	h := newHandler(projs)
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/p-1/repositories", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.RemoveRepositories(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// AddDirectives
// ---------------------------------------------------------------------------

func TestAddDirectives_Valid(t *testing.T) {
	h := newHandler(projOK())
	body := `{"directives":[{"ref":"COMMAND:build","content":"make build"}]}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/p-1/directives", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.AddDirectives(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestAddDirectives_Error(t *testing.T) {
	projs := projOK()
	projs.UpsertDirectivesFn = func(_ context.Context, _ []project.Directive) error {
		return errors.New("upsert failed")
	}
	h := newHandler(projs)
	body := `{"directives":[{"ref":"COMMAND:build","content":"x"}]}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/p-1/directives", strings.NewReader(body)))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.AddDirectives(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// ListDirectives
// ---------------------------------------------------------------------------

func TestListDirectives_NoFilter(t *testing.T) {
	projs := projOK()
	projs.ListDirectivesFn = func(_ context.Context, _ string, kind *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
		if kind != nil {
			t.Errorf("expected nil kind filter, got %v", *kind)
		}
		return []project.Directive{{Kind: project.DirectiveCommand, Name: "build", Content: "make"}}, 1, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1/directives", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListDirectives_WithKind(t *testing.T) {
	projs := projOK()
	projs.ListDirectivesFn = func(_ context.Context, _ string, kind *project.DirectiveKind, _, _ int) ([]project.Directive, int, error) {
		if kind == nil || *kind != project.DirectiveCommand {
			t.Errorf("expected COMMAND kind filter")
		}
		return []project.Directive{}, 0, nil
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1/directives?kind=command", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListDirectives_Error(t *testing.T) {
	projs := projOK()
	projs.GetByIDFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, errors.New("db error")
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1/directives", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// ---------------------------------------------------------------------------
// RemoveDirective
// ---------------------------------------------------------------------------

func TestRemoveDirective_Valid(t *testing.T) {
	h := newHandler(projOK())
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/p-1/directives/d-1", nil))
	req.SetPathValue("projectId", "p-1")
	req.SetPathValue("directiveId", "d-1")
	rec := httptest.NewRecorder()

	h.RemoveDirective(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRemoveDirective_Error(t *testing.T) {
	projs := projOK()
	projs.RemoveDirectiveFn = func(_ context.Context, _, _ string) error {
		return errors.New("not found")
	}
	h := newHandler(projs)
	req := withAuth(httptest.NewRequest(http.MethodDelete, "/v1/projects/p-1/directives/d-1", nil))
	req.SetPathValue("projectId", "p-1")
	req.SetPathValue("directiveId", "d-1")
	rec := httptest.NewRecorder()

	h.RemoveDirective(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
