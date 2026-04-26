package webhooks_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/webhooks"
	installationevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/installationevent"
	issuecommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/issuecommentevent"
	pullrequestevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestevent"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewcommentevent"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewevent"
	pushevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pushevent"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/vcs"
)

func signPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return fmt.Sprintf("sha256=%x", mac.Sum(nil))
}

func newHandler(installRepo *testutil.MockVCSInstallationRepository) *webhooks.Handler {
	return webhooks.NewHandler(
		"super-secret",
		installationevent.NewUseCase(installRepo),
		pullrequestevent.NewUseCase(),
		pullrequestreviewevent.NewUseCase(),
		pullrequestreviewcommentevent.NewUseCase(),
		issuecommentevent.NewUseCase(),
		pushevent.NewUseCase(nil),
	)
}

func defaultRepo() *testutil.MockVCSInstallationRepository {
	return &testutil.MockVCSInstallationRepository{
		UpsertFn: func(_ context.Context, _ vcs.Installation) (string, error) { return "row-1", nil },
	}
}

func sendEvent(t *testing.T, h *webhooks.Handler, eventType string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signPayload("super-secret", body))
	req.Header.Set("X-GitHub-Event", eventType)
	req.Header.Set("X-GitHub-Delivery", "delivery-1")
	rec := httptest.NewRecorder()
	h.GitHub(rec, req)
	return rec
}

// ---------------------------------------------------------------------------
// Signature gating
// ---------------------------------------------------------------------------

func TestGitHub_InvalidSignature(t *testing.T) {
	h := newHandler(defaultRepo())
	body := []byte(`{"action":"created"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", signPayload("wrong-secret", body))
	req.Header.Set("X-GitHub-Event", "installation")
	rec := httptest.NewRecorder()
	h.GitHub(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestGitHub_MissingSignature(t *testing.T) {
	h := newHandler(defaultRepo())
	body := []byte(`{"action":"created"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "installation")
	rec := httptest.NewRecorder()
	h.GitHub(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// installation event
// ---------------------------------------------------------------------------

func installationPayload(action string) map[string]any {
	return map[string]any{
		"action": action,
		"installation": map[string]any{
			"id": 12345,
			"account": map[string]any{
				"id":    777,
				"login": "octo",
				"type":  "Organization",
			},
		},
	}
}

func TestGitHub_InstallationCreated_DispatchesUpsert(t *testing.T) {
	repo := defaultRepo()
	var upserted vcs.Installation
	repo.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
		upserted = inst
		return "row-1", nil
	}
	h := newHandler(repo)
	rec := sendEvent(t, h, "installation", installationPayload("created"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if upserted.InstallationRID != "12345" || upserted.Status != vcs.InstallationStatusActive ||
		upserted.AccountLogin != "octo" || upserted.AccountType != vcs.AccountTypeOrganization {
		t.Errorf("upsert = %+v", upserted)
	}
}

func TestGitHub_InstallationDeleted_MarksDeleted(t *testing.T) {
	repo := defaultRepo()
	var upserted vcs.Installation
	repo.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
		upserted = inst
		return "row-1", nil
	}
	h := newHandler(repo)
	rec := sendEvent(t, h, "installation", installationPayload("deleted"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if upserted.Status != vcs.InstallationStatusDeleted {
		t.Errorf("status = %q, want deleted", upserted.Status)
	}
}

func TestGitHub_InstallationSuspend(t *testing.T) {
	repo := defaultRepo()
	var upserted vcs.Installation
	repo.UpsertFn = func(_ context.Context, inst vcs.Installation) (string, error) {
		upserted = inst
		return "row-1", nil
	}
	h := newHandler(repo)
	rec := sendEvent(t, h, "installation", installationPayload("suspend"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if upserted.Status != vcs.InstallationStatusSuspended {
		t.Errorf("status = %q, want suspended", upserted.Status)
	}
}

// ---------------------------------------------------------------------------
// installation_repositories: acked, no DB writes
// ---------------------------------------------------------------------------

func TestGitHub_InstallationRepositories_AckedNoUpsert(t *testing.T) {
	repo := defaultRepo()
	upsertCalls := 0
	repo.UpsertFn = func(_ context.Context, _ vcs.Installation) (string, error) {
		upsertCalls++
		return "row-1", nil
	}
	h := newHandler(repo)
	rec := sendEvent(t, h, "installation_repositories", map[string]any{
		"action": "added",
		"installation": map[string]any{
			"id": 12345,
			"account": map[string]any{"id": 1, "login": "octo", "type": "Organization"},
		},
		"repositories_added": []map[string]any{{"id": 9, "full_name": "octo/nine"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if upsertCalls != 0 {
		t.Errorf("upsert called %d times — installation_repositories must not write", upsertCalls)
	}
}

// ---------------------------------------------------------------------------
// Unknown / nil
// ---------------------------------------------------------------------------

func TestGitHub_UnknownEventReturns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "ping", map[string]any{"zen": "non sibi"})
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestGitHub_NilUseCase_NoOp(t *testing.T) {
	h := webhooks.NewHandler("super-secret", nil, nil, nil, nil, nil, nil)
	rec := sendEvent(t, h, "installation", installationPayload("created"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Additional event types (plan 03)
//
// The use cases are no-ops today (owning tickets fill in the business logic),
// so these tests verify the dispatch layer itself: valid payloads parse,
// signature gating still applies, and missing-signature payloads are rejected.
// ---------------------------------------------------------------------------

func pullRequestPayload(action string) map[string]any {
	return map[string]any{
		"action": action,
		"number": 42,
		"pull_request": map[string]any{
			"number": 42,
			"title":  "Add feature",
			"body":   "body",
			"head":   map[string]any{"sha": "abc123", "ref": "feature/x"},
			"base":   map[string]any{"ref": "main"},
		},
		"repository":   map[string]any{"id": 9, "full_name": "octo/nine"},
		"sender":       map[string]any{"login": "octo-user"},
		"installation": map[string]any{"id": 12345},
	}
}

func TestGitHub_PullRequestOpened_Returns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "pull_request", pullRequestPayload("opened"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestGitHub_PullRequestReview_Returns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "pull_request_review", map[string]any{
		"action":       "submitted",
		"pull_request": map[string]any{"number": 42},
		"review": map[string]any{
			"state": "approved",
			"body":  "lgtm",
			"user":  map[string]any{"login": "reviewer"},
		},
		"repository":   map[string]any{"id": 9, "full_name": "octo/nine"},
		"installation": map[string]any{"id": 12345},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestGitHub_PullRequestReviewComment_Returns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "pull_request_review_comment", map[string]any{
		"action":       "created",
		"pull_request": map[string]any{"number": 42},
		"comment": map[string]any{
			"id":   555,
			"body": "nit",
			"user": map[string]any{"login": "commenter"},
		},
		"repository":   map[string]any{"id": 9, "full_name": "octo/nine"},
		"installation": map[string]any{"id": 12345},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestGitHub_IssueComment_Returns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "issue_comment", map[string]any{
		"action": "created",
		"issue":  map[string]any{"number": 7},
		"comment": map[string]any{
			"id":   999,
			"body": "hello",
			"user": map[string]any{"login": "commenter"},
		},
		"repository":   map[string]any{"id": 9, "full_name": "octo/nine"},
		"installation": map[string]any{"id": 12345},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestGitHub_Push_Returns200(t *testing.T) {
	h := newHandler(defaultRepo())
	rec := sendEvent(t, h, "push", map[string]any{
		"ref":          "refs/heads/main",
		"after":        "abc123",
		"forced":       false,
		"repository":   map[string]any{"id": 9, "full_name": "octo/nine"},
		"pusher":       map[string]any{"name": "pusher-name"},
		"installation": map[string]any{"id": 12345},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestGitHub_PullRequest_InvalidSignatureStill401(t *testing.T) {
	h := newHandler(defaultRepo())
	body, _ := json.Marshal(pullRequestPayload("opened"))
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", signPayload("wrong-secret", body))
	req.Header.Set("X-GitHub-Event", "pull_request")
	rec := httptest.NewRecorder()
	h.GitHub(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Idempotency: re-delivery converges
// ---------------------------------------------------------------------------

func TestGitHub_RedeliveryIsIdempotent(t *testing.T) {
	repo := defaultRepo()
	var upserts int
	repo.UpsertFn = func(_ context.Context, _ vcs.Installation) (string, error) {
		upserts++
		return "row-1", nil
	}
	h := newHandler(repo)
	for i := 0; i < 3; i++ {
		rec := sendEvent(t, h, "installation", installationPayload("created"))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (delivery %d)", rec.Code, i)
		}
	}
	if upserts != 3 {
		t.Errorf("upserts=%d (each delivery should dispatch once; DB-level convergence is verified by the repo tests)", upserts)
	}
}
