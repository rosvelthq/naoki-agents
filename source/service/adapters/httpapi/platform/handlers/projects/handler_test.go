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
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	addisstrackers "naokiagents/service/core/application/usecases/projects/trackers/add"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	removeisstrackers "naokiagents/service/core/application/usecases/projects/trackers/remove"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
	"naokiagents/service/core/application/usecases/testutil"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

var testAccount = &domainauth.Account{ID: "a-1", Email: "alice@example.com"}

func withAccount(req *http.Request) *http.Request {
	return req.WithContext(authctx.WithAccount(req.Context(), testAccount))
}

func orgOK() *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
}

func projOK() *testutil.MockProjectRepository {
	return &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) { return "p-1", nil },
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1", Name: "my-project", BaseBranch: "main"}, nil
		},
		ListFn: func(_ context.Context, _ string) ([]project.Summary, error) {
			return []project.Summary{{Name: "proj-a", Repositories: 2, IssTrackers: 1}}, nil
		},
		DeleteFn:             func(_ context.Context, _, _ string) error { return nil },
		AddRepositoriesFn:    func(_ context.Context, _ []project.Repository) error { return nil },
		ListRepositoriesFn:   func(_ context.Context, _ string) ([]project.Repository, error) { return nil, nil },
		RemoveRepositoriesFn: func(_ context.Context, _ string, _ []string) error { return nil },
		AddIssTrackersFn:     func(_ context.Context, _ []project.IssTracker) error { return nil },
		ListIssTrackersFn:    func(_ context.Context, _ string) ([]project.IssTracker, error) { return nil, nil },
		RemoveIssTrackersFn:  func(_ context.Context, _, _, _ string) error { return nil },
		UpsertDirectivesFn:   func(_ context.Context, _ []project.Directive) error { return nil },
		ListDirectivesFn: func(_ context.Context, _ string, _ *project.DirectiveKind) ([]project.Directive, error) {
			return nil, nil
		},
		RemoveDirectivesFn: func(_ context.Context, _ string, _ project.DirectiveKind, _ string) error { return nil },
	}
}

func newHandler(orgs *testutil.MockOrganizationRepository, projs *testutil.MockProjectRepository) *projects.Handler {
	return projects.NewHandler(
		createproject.NewUseCase(orgs, projs),
		listprojects.NewUseCase(orgs, projs),
		getproject.NewUseCase(orgs, projs),
		deleteproject.NewUseCase(orgs, projs),
		addrepositories.NewUseCase(projs, orgs),
		listrepositories.NewUseCase(projs, orgs),
		removerepositories.NewUseCase(projs, orgs),
		addisstrackers.NewUseCase(projs, orgs),
		listisstrackers.NewUseCase(projs, orgs),
		removeisstrackers.NewUseCase(projs, orgs),
		adddirectives.NewUseCase(orgs, projs),
		listdirectives.NewUseCase(orgs, projs),
		removedirectives.NewUseCase(orgs, projs),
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
	h := newHandler(orgOK(), projOK())
	body := `{"name":"my-project","baseBranch":"develop"}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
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
	h := newHandler(orgOK(), projOK())
	body := `{"name":"my-project"}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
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
	h := newHandler(orgOK(), projOK())
	body := `{"baseBranch":"main"}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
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
	h := newHandler(orgOK(), projs)
	body := `{"name":"my-project"}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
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
	h := newHandler(orgOK(), projOK())
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/list", nil))
	rec := httptest.NewRecorder()

	h.ListProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	resp := decodeJSON(t, rec)
	ps, ok := resp["projects"].([]any)
	if !ok || len(ps) != 1 {
		t.Fatalf("projects count = %v, want 1", resp["projects"])
	}
}

func TestListProjects_Empty(t *testing.T) {
	projs := projOK()
	projs.ListFn = func(_ context.Context, _ string) ([]project.Summary, error) {
		return []project.Summary{}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/list", nil))
	rec := httptest.NewRecorder()

	h.ListProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListProjects_Error(t *testing.T) {
	projs := projOK()
	projs.ListFn = func(_ context.Context, _ string) ([]project.Summary, error) {
		return nil, errors.New("db error")
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/list", nil))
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
	projs.ListRepositoriesFn = func(_ context.Context, _ string) ([]project.Repository, error) {
		return []project.Repository{{LocalPath: "/repo"}}, nil
	}
	projs.ListIssTrackersFn = func(_ context.Context, _ string) ([]project.IssTracker, error) {
		return []project.IssTracker{}, nil
	}
	projs.ListDirectivesFn = func(_ context.Context, _ string, _ *project.DirectiveKind) ([]project.Directive, error) {
		return []project.Directive{}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project", nil))
	req.SetPathValue("name", "my-project")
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
	projs.GetByNameFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/missing", nil))
	req.SetPathValue("name", "missing")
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
	h := newHandler(orgOK(), projOK())
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/delete", nil))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.DeleteProject(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestDeleteProject_NotFound(t *testing.T) {
	projs := projOK()
	projs.DeleteFn = func(_ context.Context, _, _ string) error { return errors.New("not found") }
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/missing/delete", nil))
	req.SetPathValue("name", "missing")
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
	h := newHandler(orgOK(), projOK())
	body := `{"repositories":[{"ref":"git@github.com:org/repo.git"},{"ref":"/local/path"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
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
	h := newHandler(orgOK(), projs)
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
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
	projs.ListRepositoriesFn = func(_ context.Context, _ string) ([]project.Repository, error) {
		return []project.Repository{{LocalPath: "/repo"}}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories/list", nil))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.ListRepositories(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListRepositories_Error(t *testing.T) {
	projs := projOK()
	projs.GetByNameFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, errors.New("db error")
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories/list", nil))
	req.SetPathValue("name", "my-project")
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
	h := newHandler(orgOK(), projOK())
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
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
	h := newHandler(orgOK(), projs)
	body := `{"repositories":[{"ref":"/repo"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/repositories/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.RemoveRepositories(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// AddIssTrackers
// ---------------------------------------------------------------------------

func TestAddIssTrackers_Valid(t *testing.T) {
	h := newHandler(orgOK(), projOK())
	body := `{"isstrackers":[{"ref":"jira@PROJ-1"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/isstrackers", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.AddIssTrackers(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestAddIssTrackers_Error(t *testing.T) {
	projs := projOK()
	projs.AddIssTrackersFn = func(_ context.Context, _ []project.IssTracker) error {
		return errors.New("duplicate")
	}
	h := newHandler(orgOK(), projs)
	body := `{"isstrackers":[{"ref":"jira@PROJ-1"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/isstrackers", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.AddIssTrackers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// ListIssTrackers
// ---------------------------------------------------------------------------

func TestListIssTrackers_Success(t *testing.T) {
	projs := projOK()
	projs.ListIssTrackersFn = func(_ context.Context, _ string) ([]project.IssTracker, error) {
		return []project.IssTracker{{Adapter: "jira", DashboardID: "J-1", Enabled: true}}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/isstrackers/list", nil))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.ListIssTrackers(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

// ---------------------------------------------------------------------------
// RemoveIssTrackers
// ---------------------------------------------------------------------------

func TestRemoveIssTrackers_Valid(t *testing.T) {
	h := newHandler(orgOK(), projOK())
	body := `{"isstrackers":[{"ref":"jira@PROJ-1"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/isstrackers/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.RemoveIssTrackers(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRemoveIssTrackers_Error(t *testing.T) {
	projs := projOK()
	projs.RemoveIssTrackersFn = func(_ context.Context, _, _, _ string) error {
		return errors.New("not found")
	}
	h := newHandler(orgOK(), projs)
	body := `{"isstrackers":[{"ref":"jira@PROJ-1"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/isstrackers/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.RemoveIssTrackers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// ---------------------------------------------------------------------------
// AddDirectives
// ---------------------------------------------------------------------------

func TestAddDirectives_Valid(t *testing.T) {
	h := newHandler(orgOK(), projOK())
	body := `{"directives":[{"ref":"COMMAND:build","content":"make build"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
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
	h := newHandler(orgOK(), projs)
	body := `{"directives":[{"ref":"COMMAND:build","content":"x"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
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
	projs.ListDirectivesFn = func(_ context.Context, _ string, kind *project.DirectiveKind) ([]project.Directive, error) {
		if kind != nil {
			t.Errorf("expected nil kind filter, got %v", *kind)
		}
		return []project.Directive{{Kind: project.DirectiveCommand, Name: "build", Content: "make"}}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives/list", strings.NewReader(`{}`)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListDirectives_WithKind(t *testing.T) {
	projs := projOK()
	projs.ListDirectivesFn = func(_ context.Context, _ string, kind *project.DirectiveKind) ([]project.Directive, error) {
		if kind == nil || *kind != project.DirectiveCommand {
			t.Errorf("expected COMMAND kind filter")
		}
		return []project.Directive{}, nil
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives/list", strings.NewReader(`{"kind":"command"}`)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestListDirectives_Error(t *testing.T) {
	projs := projOK()
	projs.GetByNameFn = func(_ context.Context, _, _ string) (*project.Project, error) {
		return nil, errors.New("db error")
	}
	h := newHandler(orgOK(), projs)
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives/list", strings.NewReader(`{}`)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.ListDirectives(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// ---------------------------------------------------------------------------
// RemoveDirectives
// ---------------------------------------------------------------------------

func TestRemoveDirectives_Valid(t *testing.T) {
	h := newHandler(orgOK(), projOK())
	body := `{"directives":[{"ref":"COMMAND:build"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.RemoveDirectives(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRemoveDirectives_Error(t *testing.T) {
	projs := projOK()
	projs.RemoveDirectivesFn = func(_ context.Context, _ string, _ project.DirectiveKind, _ string) error {
		return errors.New("not found")
	}
	h := newHandler(orgOK(), projs)
	body := `{"directives":[{"ref":"COMMAND:build"}]}`
	req := withAccount(httptest.NewRequest(http.MethodPost, "/v1/projects/my-project/directives/remove", strings.NewReader(body)))
	req.SetPathValue("name", "my-project")
	rec := httptest.NewRecorder()

	h.RemoveDirectives(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
