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
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	"naokiagents/service/core/application/usecases/testutil"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

// Helpers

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
			return &project.Project{ID: "p-1", Name: "my-project"}, nil
		},
		ListFn: func(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "proj-a-id", Name: "proj-a", Repositories: 2}}, 1, nil
		},
		DeleteFn: func(_ context.Context, _, _ string) error { return nil },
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
		nil, // createFromBacklog not needed for existing tests
		listprojects.NewUseCase(projs),
		getproject.NewUseCase(projs),
		updateproject.NewUseCase(projs),
		deleteproject.NewUseCase(projs),
		nil, // listActiveJobs not needed for existing tests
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

// CreateProject

func TestCreateProject_Valid(t *testing.T) {
	h := newHandler(projOK())
	body := `{"name":"my-project"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)))
	rec := httptest.NewRecorder()

	h.CreateProject(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	resp := decodeJSON(t, rec)
	if resp["id"] != "p-1" {
		t.Errorf("id = %v, want %q", resp["id"], "p-1")
	}
	if resp["name"] != "my-project" {
		t.Errorf("name = %v, want %q", resp["name"], "my-project")
	}
	if resp["trackerAlias"] != "my-project" {
		t.Errorf("trackerAlias = %v, want %q", resp["trackerAlias"], "my-project")
	}
}

func TestCreateProject_MissingName(t *testing.T) {
	h := newHandler(projOK())
	body := `{}`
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

// ListProjects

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
	first, ok := ps[0].(map[string]any)
	if !ok || first["id"] != "proj-a-id" {
		t.Fatalf("items[0] = %v, want id proj-a-id", ps[0])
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

func TestGetProject_Success(t *testing.T) {
	h := newHandler(projOK())
	req := withAuth(httptest.NewRequest(http.MethodGet, "/v1/projects/p-1", nil))
	req.SetPathValue("projectId", "p-1")
	rec := httptest.NewRecorder()

	h.GetProject(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	resp := decodeJSON(t, rec)
	if resp["id"] != "p-1" {
		t.Errorf("id = %v, want %q", resp["id"], "p-1")
	}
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

// DeleteProject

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

