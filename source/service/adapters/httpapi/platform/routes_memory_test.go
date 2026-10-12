package platform_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform"
	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/orgmemory"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/memory"
)

// The org roles as the RBAC seed grants memory (see
// supabase/migrations/20261007130000_memory_permissions.sql).
var (
	memberPerms = map[string]bool{"memory:read": true, "directives:read": true}
	adminPerms  = map[string]bool{"memory:read": true, "memory:write": true, "directives:read": true, "directives:create": true}
)

type memoryRoutes struct {
	mux        http.Handler
	notes      *memorytest.OrgNotes
	directives int
}

// newTestMuxWithMemory registers the real routes with memory wired and an
// org permission check that grants exactly perms.
func newTestMuxWithMemory(t *testing.T, perms map[string]bool) *memoryRoutes {
	t.Helper()
	app := newTestApp(t)
	authProvider := &fakeAuthProvider{acct: &auth.Account{ID: "acc-1", Name: "Test", Email: "t@example.com"}}
	authH := authpkg.NewHandler(authProvider, nil, nil, nil, nil, nil)
	requirePerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if !perms[resource+":"+action] {
					httputil.WriteError(w, http.StatusForbidden, "forbidden")
					return
				}
				next(w, r)
			}
		}
	}
	noopPerm := func(string, string) func(http.HandlerFunc) http.HandlerFunc {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}

	m := &memoryRoutes{notes: memorytest.NewOrgNotes()}
	createDirective := func(context.Context, orgmemory.DirectiveDraft) (string, error) {
		m.directives++
		return memorytest.ID(900), nil
	}
	orgMemory := orgmemory.NewService(m.notes, createDirective, newNoopTxManager())
	userMemory := usermemory.NewService(memorytest.NewUserNotes())

	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, app.Container(), fakeOrgRepo{}, nil, authH, platform.AuthRoutes{},
		projectspkg.NewHandler(), nil, ticketspkg.NewHandler(), nil, nil, nil, nil, nil,
		platform.NewOrganizationsHandler(nil, fakeOrgRepo{}), platform.NewProjectMembersHandler(), platform.NewRolesHandler(nil, nil),
		nil, nil, nil, nil, nil, nil, nil,
		middleware.Auth(authProvider), requirePerm, noopPerm, nil,
		platform.NewMemoryProfileHandler(userMemory), platform.NewMemoryOrgHandler(orgMemory), nil, nil,
	)
	m.mux = mux
	return m
}

func (m *memoryRoutes) do(t *testing.T, orgID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer good-token")
	if orgID != "" {
		req.Header.Set("X-Organization-Id", orgID)
	}
	rec := httptest.NewRecorder()
	m.mux.ServeHTTP(rec, req)
	return rec
}

func (m *memoryRoutes) seed(orgID string) (lessonID, proposalID string) {
	lessonID = m.notes.Put(memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: "Use pnpm", Body: "The repo uses pnpm.", ContentHash: "h-" + orgID,
	})
	proposalID = m.notes.Put(memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteDirectiveProposal, Status: memory.NoteProposed, Origin: memory.OriginAgent,
		Title: "Draft PRs", Body: "Open a draft PR first.", ContentHash: "p-" + orgID, Tags: []string{"directive:workflow"},
		Sources: []memory.NoteSource{{Kind: memory.SourceThread, RefID: "t", Excerpt: "why"}},
	})
	return lessonID, proposalID
}

func TestMemoryRoutes_memberReadsButCannotCurate(t *testing.T) {
	t.Parallel()
	m := newTestMuxWithMemory(t, memberPerms)
	lessonID, proposalID := m.seed(testOrgID)

	if rec := m.do(t, testOrgID, http.MethodGet, "/v1/memory/notes", ""); rec.Code != http.StatusOK {
		t.Fatalf("member list: status = %d %s", rec.Code, rec.Body)
	}
	writes := []struct{ method, path, body string }{
		{http.MethodPatch, "/v1/memory/notes/" + lessonID, `{"title":"Use npm"}`},
		{http.MethodPost, "/v1/memory/notes/" + lessonID + "/archive", ""},
		{http.MethodPost, "/v1/memory/notes/" + lessonID + "/restore", ""},
		{http.MethodDelete, "/v1/memory/notes/" + lessonID, ""},
		{http.MethodPost, "/v1/memory/proposals/" + proposalID + "/approve", ""},
		{http.MethodPost, "/v1/memory/proposals/" + proposalID + "/reject", ""},
	}
	for _, w := range writes {
		if rec := m.do(t, testOrgID, w.method, w.path, w.body); rec.Code != http.StatusForbidden {
			t.Fatalf("member %s %s: status = %d, want 403", w.method, w.path, rec.Code)
		}
	}
	if n, _ := m.notes.Note(lessonID); n.Title != "Use pnpm" || n.Status != memory.NoteActive {
		t.Fatalf("a member changed the note: %+v", n)
	}
	if m.directives != 0 {
		t.Fatal("a member approved a proposal")
	}
}

func TestMemoryRoutes_approveAlsoNeedsDirectivesCreate(t *testing.T) {
	t.Parallel()
	perms := map[string]bool{"memory:read": true, "memory:write": true}
	m := newTestMuxWithMemory(t, perms)
	_, proposalID := m.seed(testOrgID)
	if rec := m.do(t, testOrgID, http.MethodPost, "/v1/memory/proposals/"+proposalID+"/approve", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("approve without directives:create: status = %d", rec.Code)
	}
	if rec := m.do(t, testOrgID, http.MethodPost, "/v1/memory/proposals/"+proposalID+"/reject", ""); rec.Code != http.StatusOK {
		t.Fatalf("reject with memory:write: status = %d %s", rec.Code, rec.Body)
	}
}

func TestMemoryRoutes_adminCuratesOnlyItsOwnOrg(t *testing.T) {
	t.Parallel()
	m := newTestMuxWithMemory(t, adminPerms)
	lessonID, proposalID := m.seed(testOrgID)
	foreignLesson, foreignProposal := m.seed(memorytest.ID(77))

	if rec := m.do(t, testOrgID, http.MethodPost, "/v1/memory/proposals/"+proposalID+"/approve", ""); rec.Code != http.StatusOK {
		t.Fatalf("admin approve: status = %d %s", rec.Code, rec.Body)
	}
	if rec := m.do(t, testOrgID, http.MethodPatch, "/v1/memory/notes/"+lessonID, `{"title":"Use pnpm workspaces"}`); rec.Code != http.StatusOK {
		t.Fatalf("admin patch: status = %d %s", rec.Code, rec.Body)
	}
	for _, r := range []struct{ method, path, body string }{
		{http.MethodPatch, "/v1/memory/notes/" + foreignLesson, `{"title":"Mine now"}`},
		{http.MethodDelete, "/v1/memory/notes/" + foreignLesson, ""},
		{http.MethodPost, "/v1/memory/proposals/" + foreignProposal + "/approve", `{"name":"Mine now"}`},
	} {
		if rec := m.do(t, testOrgID, r.method, r.path, r.body); rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s across orgs: status = %d, want 404", r.method, r.path, rec.Code)
		}
	}
}

func TestMemoryRoutes_tiers(t *testing.T) {
	t.Parallel()
	m := newTestMuxWithMemory(t, adminPerms)
	// Org memory needs the organization header.
	if rec := m.do(t, "", http.MethodGet, "/v1/memory/notes", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("org memory without org: status = %d", rec.Code)
	}
	// The account's own memory does not.
	if rec := m.do(t, "", http.MethodGet, "/v1/me/memory", ""); rec.Code != http.StatusOK {
		t.Fatalf("/v1/me/memory: status = %d %s", rec.Code, rec.Body)
	}
	if rec := m.do(t, "", http.MethodPost, "/v1/me/memory/notes", `{"body":"Call me Sir"}`); rec.Code != http.StatusCreated {
		t.Fatalf("add note: status = %d %s", rec.Code, rec.Body)
	}
}

func TestMemoryRoutes_absentWhenNotWired(t *testing.T) {
	t.Parallel()
	h := newTestMux(t)
	for _, path := range []string{"/v1/me/memory", "/v1/memory/notes"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer good-token")
		req.Header.Set("X-Organization-Id", testOrgID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s without memory: status = %d", path, rec.Code)
		}
	}
}
