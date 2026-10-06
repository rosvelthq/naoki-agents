package integrations_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	evaluatelink "naokiagents/service/core/application/usecases/vcs/resources/links/evaluate"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/infrastructure/di"
)

type evalDispatch struct {
	calls int
	err   error
}

func (d *evalDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	d.calls += len(reqs)
	if d.err != nil {
		return nil, d.err
	}
	return []job.Job{{ID: "job-1"}}, nil
}

func serveEvaluate(t *testing.T, projectID, linkID string, active []job.Job, dispatch *evalDispatch) *httptest.ResponseRecorder {
	t.Helper()
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			if id == "proj-1" || id == "proj-2" {
				return &project.Project{ID: id, OrganizationID: "org-1"}, nil
			}
			return nil, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.RepositoryLink, error) {
			if id == "link-1" {
				return &vcs.RepositoryLink{ID: "link-1", ProjectID: "proj-1", RepositoryID: "repo-1"}, nil
			}
			return nil, nil
		},
	}
	queue := &testutil.MockJobQueue{
		ListByKeysFn: func(context.Context, []string, bool) ([]job.Job, error) { return active, nil },
	}
	f := testorgscope.New()
	di.AddScoped(f.Builder(), func(_ di.Resolver) (*evaluatelink.UseCase, error) {
		return evaluatelink.NewUseCase(projects, links, queue, dispatch), nil
	})

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/{projectId}/repository-links/{linkId}/evaluate",
		newHandler("").EvaluateRepositoryLink)
	req := httptest.NewRequest(http.MethodPost, "/v1/projects/"+projectID+"/repository-links/"+linkID+"/evaluate", nil)
	req = withAuth(req)
	req = req.WithContext(f.BindOrg(req.Context(), "org-1"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func decodeEvaluate(t *testing.T, rec *httptest.ResponseRecorder) integrations.EvaluateRepositoryLinkResponse {
	t.Helper()
	var resp integrations.EvaluateRepositoryLinkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (body %s)", err, rec.Body.String())
	}
	return resp
}

func TestEvaluateRepositoryLink_Queued(t *testing.T) {
	d := &evalDispatch{}
	rec := serveEvaluate(t, "proj-1", "link-1", nil, d)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeEvaluate(t, rec).Status; got != "QUEUED" {
		t.Fatalf("status field = %q, want QUEUED", got)
	}
	if d.calls != 1 {
		t.Fatalf("enqueues = %d, want 1", d.calls)
	}
}

func TestEvaluateRepositoryLink_AlreadyRunning(t *testing.T) {
	d := &evalDispatch{}
	active := []job.Job{{ID: "job-9", Kind: job.KindNaokifileEvaluation, Status: job.StatusRunning, OrganizationID: "org-1"}}
	rec := serveEvaluate(t, "proj-1", "link-1", active, d)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeEvaluate(t, rec).Status; got != "ALREADY_RUNNING" {
		t.Fatalf("status field = %q, want ALREADY_RUNNING", got)
	}
	if d.calls != 0 {
		t.Fatalf("enqueues = %d, want 0", d.calls)
	}
}

func TestEvaluateRepositoryLink_LinkOfAnotherProject404(t *testing.T) {
	d := &evalDispatch{}
	rec := serveEvaluate(t, "proj-2", "link-1", nil, d)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
	if d.calls != 0 {
		t.Fatalf("enqueues = %d, want 0", d.calls)
	}
}

func TestEvaluateRepositoryLink_UnknownLink404(t *testing.T) {
	rec := serveEvaluate(t, "proj-1", "link-x", nil, &evalDispatch{})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestEvaluateRepositoryLink_EnqueueFailure500(t *testing.T) {
	rec := serveEvaluate(t, "proj-1", "link-1", nil, &evalDispatch{err: errors.New("queue down")})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestEvaluateRepositoryLink_MissingScope403(t *testing.T) {
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repository-links/link-1/evaluate", nil))
	req.SetPathValue("projectId", "proj-1")
	req.SetPathValue("linkId", "link-1")
	rec := httptest.NewRecorder()
	newHandler("").EvaluateRepositoryLink(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without an organization scope", rec.Code)
	}
}

func TestEvaluateRepositoryLink_UseCaseNotWired500(t *testing.T) {
	f := testorgscope.New()
	req := withAuth(httptest.NewRequest(http.MethodPost, "/v1/projects/proj-1/repository-links/link-1/evaluate", nil))
	req = req.WithContext(f.BindOrg(req.Context(), "org-1"))
	req.SetPathValue("projectId", "proj-1")
	req.SetPathValue("linkId", "link-1")
	rec := httptest.NewRecorder()
	newHandler("").EvaluateRepositoryLink(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 when the use case is not registered", rec.Code)
	}
}
