package memoryorg_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/memoryorg"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/orgmemory"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

var (
	org      = memorytest.ID(1)
	otherOrg = memorytest.ID(2)
	project  = memorytest.ID(10)
	repoID   = memorytest.ID(20)
	admin    = memorytest.ID(30)
	thread   = memorytest.ID(40)
)

type noTx struct{}

func (noTx) Commit() error   { return nil }
func (noTx) Rollback() error { return nil }

type txManager struct{}

func (txManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	return ctx, noTx{}, nil
}

type directives struct {
	created []orgmemory.DirectiveDraft
	taken   map[string]bool
}

func (d *directives) create(_ context.Context, draft orgmemory.DirectiveDraft) (string, error) {
	if d.taken[draft.Name] {
		return "", organization.ErrCatalogNameTaken
	}
	d.created = append(d.created, draft)
	return memorytest.ID(500 + len(d.created)), nil
}

type fixture struct {
	repo       *memorytest.OrgNotes
	directives *directives
	mux        *http.ServeMux
}

func newFixture() *fixture {
	f := &fixture{repo: memorytest.NewOrgNotes(), directives: &directives{taken: map[string]bool{}}}
	h := memoryorg.NewHandler(orgmemory.NewService(f.repo, f.directives.create, txManager{}))
	f.mux = http.NewServeMux()
	f.mux.HandleFunc("GET /v1/memory/notes", h.List)
	f.mux.HandleFunc("PATCH /v1/memory/notes/{noteId}", h.Patch)
	f.mux.HandleFunc("POST /v1/memory/notes/{noteId}/archive", h.Archive)
	f.mux.HandleFunc("POST /v1/memory/notes/{noteId}/restore", h.Restore)
	f.mux.HandleFunc("DELETE /v1/memory/notes/{noteId}", h.Delete)
	f.mux.HandleFunc("POST /v1/memory/proposals/{noteId}/approve", h.Approve)
	f.mux.HandleFunc("POST /v1/memory/proposals/{noteId}/reject", h.Reject)
	return f
}

// do sends a request as admin in orgID, as the Organization middleware would
// have bound it.
func (f *fixture) do(t *testing.T, orgID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: admin})
	ctx = input.WithContextOrganizationID(ctx, orgID)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func lesson(orgID, title string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: title, Body: "body of " + title, ContentHash: memory.ContentHash(title, "body of "+title),
	}
}

func proposal(orgID, name string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, ProjectID: project, Kind: memory.NoteDirectiveProposal, Status: memory.NoteProposed,
		Origin: memory.OriginAgent, Title: name, Body: "Open a draft PR first.", ContentHash: name,
		Tags:    []string{"directive:workflow"},
		Sources: []memory.NoteSource{{Kind: memory.SourceThread, RefID: thread, Excerpt: "The team reviews early."}},
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type listJSON struct {
	Notes      []map[string]any `json:"notes"`
	NextCursor *string          `json:"nextCursor"`
}

func TestListHasTheContractShape(t *testing.T) {
	f := newFixture()
	n := lesson(org, "Use pnpm")
	n.ProjectID, n.RepositoryID, n.Tags = project, repoID, []string{"node"}
	f.repo.ProjectNames[project] = "Storefront"
	f.repo.RepositoryNames[repoID] = "acme/web"
	f.repo.Put(n)

	rec := f.do(t, org, http.MethodGet, "/v1/memory/notes", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	got := decode[listJSON](t, rec)
	if len(got.Notes) != 1 || got.NextCursor != nil {
		t.Fatalf("list = %+v", got)
	}
	note := got.Notes[0]
	for _, field := range []string{
		"id", "kind", "status", "title", "body", "origin", "trust", "tags", "projectId", "projectName",
		"repositoryId", "repositoryName", "uses", "helpful", "harmful", "lastUsedAt", "anchor", "proposal",
		"createdAt", "updatedAt", "archivedAt",
	} {
		if _, ok := note[field]; !ok {
			t.Fatalf("missing field %q in %v", field, note)
		}
	}
	if len(note) != 21 {
		t.Fatalf("unexpected fields: %v", note)
	}
	if note["kind"] != "LESSON" || note["status"] != "ACTIVE" || note["projectName"] != "Storefront" ||
		note["repositoryName"] != "acme/web" || note["proposal"] != nil || note["archivedAt"] != nil || note["trust"] != float64(100) {
		t.Fatalf("note = %v", note)
	}
}

func TestListFiltersAndProposalShape(t *testing.T) {
	f := newFixture()
	f.repo.Put(lesson(org, "Active lesson"))
	f.repo.Put(proposal(org, "Draft PRs"))
	f.repo.Put(proposal(otherOrg, "Their proposal"))

	got := decode[listJSON](t, f.do(t, org, http.MethodGet, "/v1/memory/notes?status=PROPOSED&kind=DIRECTIVE_PROPOSAL", ""))
	if len(got.Notes) != 1 || got.Notes[0]["title"] != "Draft PRs" {
		t.Fatalf("proposals = %+v", got.Notes)
	}
	p, _ := got.Notes[0]["proposal"].(map[string]any)
	if p["directiveKind"] != "WORKFLOW" || p["why"] != "The team reviews early." {
		t.Fatalf("proposal = %v", got.Notes[0]["proposal"])
	}

	for _, q := range []string{"status=GONE", "kind=NOTE", "projectId=nope", "repositoryId=1", "cursor=bm9wZQ", "cursor=!!"} {
		if rec := f.do(t, org, http.MethodGet, "/v1/memory/notes?"+q, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d", q, rec.Code)
		}
	}
}

func TestListPagesByCursor(t *testing.T) {
	f := newFixture()
	for i := 0; i < memory.OrgNotesPageMax+5; i++ {
		f.repo.Put(lesson(org, fmt.Sprintf("Lesson %03d", i)))
	}
	first := decode[listJSON](t, f.do(t, org, http.MethodGet, "/v1/memory/notes", ""))
	if len(first.Notes) != memory.OrgNotesPageMax || first.NextCursor == nil {
		t.Fatalf("first page: %d notes, cursor %v", len(first.Notes), first.NextCursor)
	}
	if first.Notes[0]["title"] != "Lesson 054" {
		t.Fatalf("not newest first: %v", first.Notes[0]["title"])
	}
	second := decode[listJSON](t, f.do(t, org, http.MethodGet, "/v1/memory/notes?cursor="+*first.NextCursor, ""))
	if len(second.Notes) != 5 || second.NextCursor != nil || second.Notes[4]["title"] != "Lesson 000" {
		t.Fatalf("second page: %d notes, cursor %v", len(second.Notes), second.NextCursor)
	}
}

func TestAnotherOrgsNoteIsNotFoundEverywhere(t *testing.T) {
	f := newFixture()
	theirLesson := f.repo.Put(lesson(otherOrg, "Their lesson"))
	theirProposal := f.repo.Put(proposal(otherOrg, "Their proposal"))
	requests := []struct{ method, path, body string }{
		{http.MethodPatch, "/v1/memory/notes/" + theirLesson, `{"title":"Mine now"}`},
		{http.MethodPost, "/v1/memory/notes/" + theirLesson + "/archive", ""},
		{http.MethodPost, "/v1/memory/notes/" + theirLesson + "/restore", ""},
		{http.MethodDelete, "/v1/memory/notes/" + theirLesson, ""},
		{http.MethodPost, "/v1/memory/proposals/" + theirProposal + "/approve", ""},
		{http.MethodPost, "/v1/memory/proposals/" + theirProposal + "/reject", ""},
		{http.MethodDelete, "/v1/memory/notes/not-a-uuid", ""},
	}
	for _, r := range requests {
		if rec := f.do(t, org, r.method, r.path, r.body); rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status = %d, want 404 (%s)", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if len(f.directives.created) != 0 {
		t.Fatal("a directive was created")
	}
}

func TestPatchScrubsAndConflicts(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(lesson(org, "Deploy"))
	f.repo.Put(lesson(org, "Existing"))

	rec := f.do(t, org, http.MethodPatch, "/v1/memory/notes/"+id, `{"body":"Deploy with token=ghp_abcdefghijklmnopqrstuvwxyz0123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	got := decode[map[string]any](t, rec)
	if body, _ := got["body"].(string); strings.Contains(body, "ghp_") || got["origin"] != "HUMAN" || got["trust"] != float64(100) {
		t.Fatalf("patched = %v", got)
	}

	rec = f.do(t, org, http.MethodPatch, "/v1/memory/notes/"+id, `{"title":"Existing","body":"body of Existing"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate: status = %d %s", rec.Code, rec.Body)
	}
	pid := f.repo.Put(proposal(org, "Draft PRs"))
	if rec := f.do(t, org, http.MethodPatch, "/v1/memory/notes/"+pid, `{"title":"Edited"}`); rec.Code != http.StatusConflict {
		t.Fatalf("proposal: status = %d", rec.Code)
	}
	if rec := f.do(t, org, http.MethodPatch, "/v1/memory/notes/"+id, `{"kind":"MAP"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: status = %d", rec.Code)
	}
}

func TestArchiveRestoreDelete(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(lesson(org, "Lesson"))
	rec := f.do(t, org, http.MethodPost, "/v1/memory/notes/"+id+"/archive", "")
	if got := decode[map[string]any](t, rec); rec.Code != http.StatusOK || got["status"] != "ARCHIVED" || got["archivedAt"] == nil {
		t.Fatalf("archive: %d %v", rec.Code, got)
	}
	rec = f.do(t, org, http.MethodPost, "/v1/memory/notes/"+id+"/restore", "")
	if got := decode[map[string]any](t, rec); rec.Code != http.StatusOK || got["status"] != "ACTIVE" {
		t.Fatalf("restore: %d %v", rec.Code, got)
	}
	if rec := f.do(t, org, http.MethodPost, "/v1/memory/notes/"+id+"/restore", ""); rec.Code != http.StatusConflict {
		t.Fatalf("restore active: status = %d", rec.Code)
	}
	if rec := f.do(t, org, http.MethodDelete, "/v1/memory/notes/"+id, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d", rec.Code)
	}
	if _, ok := f.repo.Note(id); ok {
		t.Fatal("note not deleted")
	}
}

func TestApproveCreatesTheDirectiveWithTheProjectRel(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(proposal(org, "Draft PRs"))

	rec := f.do(t, org, http.MethodPost, "/v1/memory/proposals/"+id+"/approve", `{"name":"Draft pull requests"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		DirectiveID string         `json:"directiveId"`
		Note        map[string]any `json:"note"`
	}](t, rec)
	if got.DirectiveID != memorytest.ID(501) || got.Note["status"] != "ARCHIVED" {
		t.Fatalf("response = %+v", got)
	}
	if len(f.directives.created) != 1 {
		t.Fatalf("created = %+v", f.directives.created)
	}
	d := f.directives.created[0]
	if d.Name != "Draft pull requests" || d.Content != "Open a draft PR first." || d.Kind != organization.DirectiveWorkflow ||
		len(d.Rel.Projects) != 1 || d.Rel.Projects[0] != project || d.OrganizationID != org {
		t.Fatalf("directive = %+v", d)
	}
	if n, _ := f.repo.Note(id); n.ApprovedBy != admin {
		t.Fatalf("approved_by = %q", n.ApprovedBy)
	}
	if rec := f.do(t, org, http.MethodPost, "/v1/memory/proposals/"+id+"/approve", ""); rec.Code != http.StatusConflict {
		t.Fatalf("approve twice: status = %d", rec.Code)
	}
}

func TestApproveNameTakenIsConflictAndKeepsTheProposal(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(proposal(org, "Draft PRs"))
	f.directives.taken["Draft PRs"] = true
	if rec := f.do(t, org, http.MethodPost, "/v1/memory/proposals/"+id+"/approve", ""); rec.Code != http.StatusConflict {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	if n, _ := f.repo.Note(id); n.Status != memory.NoteProposed {
		t.Fatalf("status = %s", n.Status)
	}
}

func TestRejectOnlyProposals(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(proposal(org, "Draft PRs"))
	rec := f.do(t, org, http.MethodPost, "/v1/memory/proposals/"+id+"/reject", "")
	if got := decode[map[string]any](t, rec); rec.Code != http.StatusOK || got["status"] != "REJECTED" {
		t.Fatalf("reject: %d %v", rec.Code, got)
	}
	lessonID := f.repo.Put(lesson(org, "Lesson"))
	if rec := f.do(t, org, http.MethodPost, "/v1/memory/proposals/"+lessonID+"/reject", ""); rec.Code != http.StatusConflict {
		t.Fatalf("reject lesson: status = %d", rec.Code)
	}
}
