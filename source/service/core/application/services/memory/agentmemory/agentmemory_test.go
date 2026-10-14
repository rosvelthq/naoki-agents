package agentmemory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

type fakePlatform struct {
	audience string
	tags     []string
	refs     []memory.NoteRef
	err      error
}

func (f *fakePlatform) ListIndex(_ context.Context, audience string, tags []string) ([]memory.NoteRef, error) {
	f.audience, f.tags = audience, tags
	return f.refs, f.err
}
func (f *fakePlatform) Get(context.Context, string) (*memory.PlatformNote, error) { return nil, nil }
func (f *fakePlatform) Search(context.Context, string, []string, int) ([]memory.NoteRef, error) {
	return nil, nil
}

type fakeOrg struct {
	org          string
	scope        memory.OrgScope
	refs         []memory.NoteRef
	calls        int
	notes        map[string]memory.OrgNote
	deltas       []memory.CounterDelta
	counterCalls int
}

func (f *fakeOrg) ListIndex(_ context.Context, orgID string, scope memory.OrgScope) ([]memory.NoteRef, error) {
	f.calls++
	f.org, f.scope = orgID, scope
	return f.refs, nil
}
func (f *fakeOrg) Create(context.Context, string, memory.OrgNote) (string, error) { return "", nil }
func (f *fakeOrg) Get(_ context.Context, orgID, id string) (*memory.OrgNote, error) {
	n, ok := f.notes[id]
	if !ok || n.OrganizationID != orgID {
		return nil, nil
	}
	return &n, nil
}
func (f *fakeOrg) Search(context.Context, string, memory.OrgScope, string, []string, int) ([]memory.NoteRef, error) {
	return nil, nil
}
func (f *fakeOrg) Archive(context.Context, string, string) error           { return nil }
func (f *fakeOrg) Supersede(context.Context, string, string, string) error { return nil }
func (f *fakeOrg) ApplyCounters(_ context.Context, orgID string, deltas []memory.CounterDelta) error {
	f.counterCalls++
	for _, delta := range deltas {
		if note, ok := f.notes[delta.NoteID]; ok && note.OrganizationID == orgID {
			f.deltas = append(f.deltas, delta)
		}
	}
	return nil
}

type fakeUsers struct {
	account string
	notes   []memory.UserNote
	calls   int
}

func (f *fakeUsers) List(_ context.Context, accountID string) ([]memory.UserNote, error) {
	f.calls++
	f.account = accountID
	return f.notes, nil
}
func (f *fakeUsers) UpsertProfile(context.Context, string, memory.ProfileKey, string, memory.UserNoteOrigin) error {
	return nil
}
func (f *fakeUsers) AddNote(context.Context, string, string, memory.UserNoteOrigin) (string, error) {
	return "", nil
}
func (f *fakeUsers) DeleteNote(context.Context, string, string) error { return nil }

func TestLoadMergesThreeOwnersAndPassesTheScope(t *testing.T) {
	p := &fakePlatform{refs: []memory.NoteRef{{ID: "p1", Title: "Vite host"}}}
	o := &fakeOrg{refs: []memory.NoteRef{{ID: "o1", Title: "Use pnpm"}}}
	u := &fakeUsers{notes: []memory.UserNote{
		{Key: memory.KeyAddress, Body: "FORMAL"},
		{Body: "Call me Sir"},
	}}
	svc := NewService(p, o, u)

	got, err := svc.Load(context.Background(), interfaces.AgentMemoryRequest{
		OrganizationID: "org", AccountID: "acc", ProjectID: "prj", RepositoryID: "repo",
		Audience: "naokifile", Tags: []string{"node"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Platform) != 1 || got.Platform[0].ID != "p1" || len(got.Org) != 1 || got.Org[0].ID != "o1" {
		t.Fatalf("indexes = %+v", got)
	}
	if got.Profile.Address != "FORMAL" || len(got.Profile.Notes) != 1 {
		t.Fatalf("profile = %+v", got.Profile)
	}
	if p.audience != "naokifile" || len(p.tags) != 1 {
		t.Fatalf("platform query = %q %v", p.audience, p.tags)
	}
	if o.org != "org" || o.scope.ProjectID != "prj" || o.scope.RepositoryID != "repo" || u.account != "acc" {
		t.Fatalf("scoping: org=%q scope=%+v account=%q", o.org, o.scope, u.account)
	}
}

func TestLoadRequiresAnOrganizationAndTouchesNothingWithout(t *testing.T) {
	o, u := &fakeOrg{}, &fakeUsers{}
	svc := NewService(&fakePlatform{}, o, u)
	if _, err := svc.Load(context.Background(), interfaces.AgentMemoryRequest{AccountID: "acc"}); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
	if o.calls+u.calls != 0 {
		t.Fatal("queried without an organization")
	}
}

func TestLoadSkipsTheProfileWithoutAnAccount(t *testing.T) {
	u := &fakeUsers{}
	svc := NewService(&fakePlatform{}, &fakeOrg{}, u)
	got, err := svc.Load(context.Background(), interfaces.AgentMemoryRequest{OrganizationID: "org"})
	if err != nil || !got.Profile.Empty() || u.calls != 0 {
		t.Fatalf("got=%+v err=%v calls=%d", got, err, u.calls)
	}
}

func TestLoadFailsWhenASourceFails(t *testing.T) {
	boom := errors.New("db down")
	svc := NewService(&fakePlatform{err: boom}, &fakeOrg{}, &fakeUsers{})
	if _, err := svc.Load(context.Background(), interfaces.AgentMemoryRequest{OrganizationID: "org"}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadCapsTheIndexes(t *testing.T) {
	var many []memory.NoteRef
	for i := 0; i < 100; i++ {
		many = append(many, memory.NoteRef{ID: "x"})
	}
	svc := NewService(&fakePlatform{refs: many}, &fakeOrg{refs: many}, &fakeUsers{})
	got, _ := svc.Load(context.Background(), interfaces.AgentMemoryRequest{OrganizationID: "org"})
	if len(got.Platform) != maxPlatformIndex || len(got.Org) != maxOrgIndex {
		t.Fatalf("lens = %d %d", len(got.Platform), len(got.Org))
	}
}

func TestNewServiceRejectsMissingDependencies(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	NewService(nil, &fakeOrg{}, &fakeUsers{})
}

func TestMemoryReadToolOnlyOpensNotesVisibleToTheAssistant(t *testing.T) {
	visible := memory.OrgNote{ID: memoryID(1), OrganizationID: "org-a", ProjectID: "project-a", Status: memory.NoteActive, Title: "Run tests", Body: "go test ./..."}
	otherProject := memory.OrgNote{ID: memoryID(2), OrganizationID: "org-a", ProjectID: "project-b", Status: memory.NoteActive, Title: "Other", Body: "hidden"}
	otherOrg := memory.OrgNote{ID: memoryID(3), OrganizationID: "org-b", Status: memory.NoteActive, Title: "Other org", Body: "hidden"}
	org := &fakeOrg{notes: map[string]memory.OrgNote{visible.ID: visible, otherProject.ID: otherProject, otherOrg.ID: otherOrg}}
	svc := NewService(&fakePlatform{}, org, &fakeUsers{})
	uses := svc.NewUseCollector()
	tools := svc.Tools(interfaces.AssistantMemoryScope{OrganizationID: "org-a", ProjectID: "project-a"}, uses)
	if len(tools) != 1 || tools[0].Schema().Name != "memory_read" {
		t.Fatalf("tools = %#v", tools)
	}

	read := func(id string) string {
		t.Helper()
		arguments, err := json.Marshal(map[string]string{"id": id})
		if err != nil {
			t.Fatal(err)
		}
		out, err := tools[0].Execute(context.Background(), output.LLMToolCall{Name: "memory_read", Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		return out.Content
	}
	if got := read(visible.ID); !strings.Contains(got, visible.Body) {
		t.Fatalf("visible note = %q", got)
	}
	for _, id := range []string{otherProject.ID, otherOrg.ID} {
		if got := read(id); got != "no such note" {
			t.Fatalf("out-of-scope note %s = %q", id, got)
		}
	}
	if ids := uses.IDs(); len(ids) != 1 || ids[0] != visible.ID {
		t.Fatalf("uses = %v", ids)
	}
}

func TestRecordUseWritesOneDeduplicatedBatch(t *testing.T) {
	id := memoryID(10)
	org := &fakeOrg{notes: map[string]memory.OrgNote{id: {ID: id, OrganizationID: "org-a", Status: memory.NoteActive}}}
	svc := NewService(&fakePlatform{}, org, &fakeUsers{})
	if err := svc.RecordUse(context.Background(), "org-a", []string{id, id}); err != nil {
		t.Fatal(err)
	}
	if org.counterCalls != 1 || len(org.deltas) != 1 || org.deltas[0].NoteID != id || org.deltas[0].Uses != 1 || org.deltas[0].UsedAt.IsZero() {
		t.Fatalf("deltas = %+v", org.deltas)
	}
}

func TestRecordUseSkipsEmptyBatch(t *testing.T) {
	org := &fakeOrg{}
	svc := NewService(&fakePlatform{}, org, &fakeUsers{})
	if err := svc.RecordUse(context.Background(), "org-a", nil); err != nil {
		t.Fatal(err)
	}
	if org.counterCalls != 0 {
		t.Fatalf("counter calls = %d", org.counterCalls)
	}
}

func memoryID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
