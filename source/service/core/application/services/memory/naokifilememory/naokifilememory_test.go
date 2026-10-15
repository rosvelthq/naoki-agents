package naokifilememory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
)

const (
	orgA  = "00000000-0000-0000-0000-00000000000a"
	orgB  = "00000000-0000-0000-0000-00000000000b"
	repo1 = "00000000-0000-0000-0000-0000000000r1"
	repo2 = "00000000-0000-0000-0000-0000000000r2"
)

func uid(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

// ---- fakes -----------------------------------------------------------------

type fakeAgent struct {
	req interfaces.AgentMemoryRequest
	out interfaces.AgentMemory
	err error
}

func (f *fakeAgent) Load(_ context.Context, req interfaces.AgentMemoryRequest) (interfaces.AgentMemory, error) {
	f.req = req
	return f.out, f.err
}

type fakePlatform struct {
	notes    map[string]memory.PlatformNote
	searched []memory.NoteRef
}

func (f *fakePlatform) ListIndex(context.Context, string, []string) ([]memory.NoteRef, error) {
	return nil, nil
}
func (f *fakePlatform) Get(_ context.Context, id string) (*memory.PlatformNote, error) {
	if n, ok := f.notes[id]; ok {
		return &n, nil
	}
	return nil, nil
}
func (f *fakePlatform) Search(_ context.Context, _ string, _ []string, limit int) ([]memory.NoteRef, error) {
	return f.searched, nil
}

// fakeOrg enforces the org on every call, like the real repository.
type fakeOrg struct {
	notes      map[string]*memory.OrgNote
	order      []string // creation order, oldest first
	next       int
	searched   map[string][]memory.NoteRef // by org
	createErr  error
	archived   []string
	superseded map[string]string
	deltas     []memory.CounterDelta
}

func newFakeOrg() *fakeOrg {
	return &fakeOrg{notes: map[string]*memory.OrgNote{}, searched: map[string][]memory.NoteRef{}, superseded: map[string]string{}}
}

func (f *fakeOrg) add(n memory.OrgNote) string {
	f.next++
	n.ID = uid(f.next)
	if n.Status == "" {
		n.Status = memory.NoteActive
	}
	f.notes[n.ID] = &n
	f.order = append(f.order, n.ID)
	return n.ID
}

func (f *fakeOrg) Create(_ context.Context, orgID string, n memory.OrgNote) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	if n.OrganizationID != orgID {
		return "", memory.ErrInvalid
	}
	return f.add(n), nil
}
func (f *fakeOrg) Get(_ context.Context, orgID, id string) (*memory.OrgNote, error) {
	if n, ok := f.notes[id]; ok && n.OrganizationID == orgID {
		c := *n
		return &c, nil
	}
	return nil, nil
}
func (f *fakeOrg) ListIndex(_ context.Context, orgID string, scope memory.OrgScope) ([]memory.NoteRef, error) {
	var refs []memory.NoteRef
	for i := len(f.order) - 1; i >= 0; i-- { // newest first
		n := f.notes[f.order[i]]
		if n.OrganizationID != orgID || n.Status != memory.NoteActive {
			continue
		}
		if n.RepositoryID != "" && n.RepositoryID != scope.RepositoryID {
			continue
		}
		refs = append(refs, memory.NoteRef{ID: n.ID, Kind: string(n.Kind), Title: n.Title, Tags: n.Tags})
	}
	return refs, nil
}
func (f *fakeOrg) Search(_ context.Context, orgID string, _ memory.OrgScope, _ string, _ []string, _ int) ([]memory.NoteRef, error) {
	return f.searched[orgID], nil
}
func (f *fakeOrg) Archive(_ context.Context, orgID, id string) error {
	n, ok := f.notes[id]
	if !ok || n.OrganizationID != orgID || n.Status == memory.NoteArchived {
		return memory.ErrNoteNotFound
	}
	n.Status = memory.NoteArchived
	f.archived = append(f.archived, id)
	return nil
}
func (f *fakeOrg) Supersede(ctx context.Context, orgID, oldID, newID string) error {
	n, ok := f.notes[oldID]
	if !ok || n.OrganizationID != orgID || n.SupersededBy != "" {
		return memory.ErrNoteNotFound
	}
	if n.Status != memory.NoteArchived {
		if err := f.Archive(ctx, orgID, oldID); err != nil {
			return err
		}
	}
	f.notes[oldID].SupersededBy = newID
	f.superseded[oldID] = newID
	return nil
}
func (f *fakeOrg) ApplyCounters(_ context.Context, orgID string, deltas []memory.CounterDelta) error {
	for _, d := range deltas {
		if n := f.notes[d.NoteID]; n != nil && n.OrganizationID == orgID {
			f.deltas = append(f.deltas, d)
		}
	}
	return nil
}

type fakeLinks struct {
	orgs map[string][]string
	err  error
}

func (f fakeLinks) ListOrganizationIDsByRepositoryID(_ context.Context, repoID string) ([]string, error) {
	return f.orgs[repoID], f.err
}

func newSvc() (*Service, *fakeAgent, *fakePlatform, *fakeOrg) {
	agent := &fakeAgent{}
	plat := &fakePlatform{notes: map[string]memory.PlatformNote{}}
	org := newFakeOrg()
	links := fakeLinks{orgs: map[string][]string{repo1: {orgA}, repo2: {orgB}}}
	return NewService(agent, plat, org, links), agent, plat, org
}

var scopeA = interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: repo1}

// ---- Section ---------------------------------------------------------------

func TestSectionAsksForTheJobsScopeAndRendersBestPlatformNotes(t *testing.T) {
	svc, agent, plat, _ := newSvc()
	var refs []memory.NoteRef
	for i := 1; i <= 7; i++ {
		id := uid(100 + i)
		tags := []string{"node"}
		if i == 7 {
			tags = []string{"node", "next"} // best match, listed last
		}
		refs = append(refs, memory.NoteRef{ID: id, Title: fmt.Sprintf("note %d", i), Tags: tags})
		plat.notes[id] = memory.PlatformNote{ID: id, Title: fmt.Sprintf("note %d", i), Body: fmt.Sprintf("body %d", i), Tags: tags}
	}
	refs = append(refs, memory.NoteRef{ID: uid(200), Title: "unrelated", Tags: []string{"rust"}})
	plat.notes[uid(200)] = memory.PlatformNote{ID: uid(200), Title: "unrelated", Body: "rust body", Tags: []string{"rust"}}
	agent.out = interfaces.AgentMemory{
		Platform: refs,
		Org:      []memory.NoteRef{{ID: uid(300), Title: "How this repository runs"}},
	}

	got, err := svc.Section(context.Background(), scopeA, []string{"node", "next"})
	if err != nil {
		t.Fatal(err)
	}
	if agent.req.OrganizationID != orgA || agent.req.RepositoryID != repo1 || agent.req.Audience != "naokifile" {
		t.Fatalf("load request = %+v", agent.req)
	}
	if n := strings.Count(got, "<platform "); n != 5 {
		t.Fatalf("platform bodies = %d, want 5:\n%s", n, got)
	}
	if !strings.Contains(got, "body 7") || strings.Contains(got, "rust body") {
		t.Fatalf("best match missing or unrelated note shown:\n%s", got)
	}
	if !strings.Contains(got, "- ["+uid(300)+"] How this repository runs") {
		t.Fatalf("org index missing:\n%s", got)
	}
}

func TestSectionWithoutTagsShowsNoPlatformBodies(t *testing.T) {
	svc, agent, plat, _ := newSvc()
	plat.notes[uid(1)] = memory.PlatformNote{ID: uid(1), Title: "t", Body: "secret recipe", Tags: []string{"node"}}
	agent.out = interfaces.AgentMemory{
		Platform: []memory.NoteRef{{ID: uid(1), Title: "t", Tags: []string{"node"}}},
		Org:      []memory.NoteRef{{ID: uid(2), Title: "Index entry"}},
	}
	got, err := svc.Section(context.Background(), scopeA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "<platform") || !strings.Contains(got, "Index entry") {
		t.Fatalf("section:\n%s", got)
	}
}

func TestSectionHidesObsoleteProfileNotes(t *testing.T) {
	svc, agent, _, _ := newSvc()
	agent.out = interfaces.AgentMemory{Org: []memory.NoteRef{
		{ID: uid(1), Title: "Conventions", Tags: []string{"profile:conventions"}},
		{ID: uid(2), Title: "Design & colors", Tags: []string{"profile:design_colors"}},
	}}
	got, err := svc.Section(context.Background(), scopeA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Conventions") || strings.Contains(got, "Design & colors") {
		t.Fatalf("section:\n%s", got)
	}
}

func TestSectionEmptyAndErrors(t *testing.T) {
	svc, agent, _, _ := newSvc()
	if got, err := svc.Section(context.Background(), scopeA, []string{"node"}); err != nil || got != "" {
		t.Fatalf("empty memory: %q, %v", got, err)
	}
	agent.err = errors.New("db down")
	if _, err := svc.Section(context.Background(), scopeA, nil); err == nil {
		t.Fatal("a load failure must reach the caller so it can run without memory")
	}
	if _, err := svc.Section(context.Background(), interfaces.NaokifileMemoryScope{}, nil); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("empty scope: %v", err)
	}
}

// ---- Search ----------------------------------------------------------------

func TestSearchAlternatesOwnersAndCapsAtEight(t *testing.T) {
	svc, _, plat, org := newSvc()
	for i := 0; i < 8; i++ {
		plat.searched = append(plat.searched, memory.NoteRef{ID: uid(i + 1), Title: fmt.Sprintf("plat %d", i)})
		org.searched[orgA] = append(org.searched[orgA], memory.NoteRef{ID: uid(i + 50), Title: fmt.Sprintf("repo %d", i)})
	}
	hits, err := svc.Search(context.Background(), scopeA, "vite", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 8 {
		t.Fatalf("hits = %d", len(hits))
	}
	if hits[0].Scope != "platform" || hits[1].Scope != "repo" || hits[0].Title != "plat 0" || hits[1].Title != "repo 0" {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestSearchNeverReturnsAnotherOrgsNotes(t *testing.T) {
	svc, _, _, org := newSvc()
	org.searched[orgB] = []memory.NoteRef{{ID: uid(9), Title: "org B only"}}
	hits, err := svc.Search(context.Background(), scopeA, "anything", nil)
	if err != nil || len(hits) != 0 {
		t.Fatalf("hits = %+v, %v", hits, err)
	}
	if _, err := svc.Search(context.Background(), scopeA, "  ", nil); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("blank query: %v", err)
	}
}

// ---- Read ------------------------------------------------------------------

func TestReadIsBoundToTheJobsOrganization(t *testing.T) {
	svc, _, _, org := newSvc()
	idB := org.add(memory.OrgNote{OrganizationID: orgB, RepositoryID: repo2, Title: "B secret", Body: "b body", Kind: memory.NoteLesson})
	if _, err := svc.Read(context.Background(), scopeA, idB); !errors.Is(err, memory.ErrNoteNotFound) {
		t.Fatalf("org A read org B's note: %v", err)
	}
	idA := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Title: "A note", Body: "a body", Kind: memory.NoteLesson})
	got, err := svc.Read(context.Background(), scopeA, idA)
	if err != nil || got.Body != "a body" || got.Scope != "repo" {
		t.Fatalf("read own note: %+v, %v", got, err)
	}
}

func TestReadHidesOtherRepositoriesProjectsArchivedAndOtherAudiences(t *testing.T) {
	svc, _, _, org := newSvc()
	hidden := map[string]memory.OrgNote{
		"other repo":     {OrganizationID: orgA, RepositoryID: repo2, Title: "x", Body: "x", Kind: memory.NoteLesson},
		"project note":   {OrganizationID: orgA, RepositoryID: repo1, ProjectID: "p", Title: "x", Body: "x", Kind: memory.NoteLesson},
		"archived":       {OrganizationID: orgA, RepositoryID: repo1, Status: memory.NoteArchived, Title: "x", Body: "x", Kind: memory.NoteLesson},
		"other audience": {OrganizationID: orgA, RepositoryID: repo1, Audience: []string{"assistant"}, Title: "x", Body: "x", Kind: memory.NoteLesson},
	}
	for name, n := range hidden {
		id := org.add(n)
		if _, err := svc.Read(context.Background(), scopeA, id); !errors.Is(err, memory.ErrNoteNotFound) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	orgWide := org.add(memory.OrgNote{OrganizationID: orgA, Title: "org wide", Body: "ok", Kind: memory.NoteFact})
	if _, err := svc.Read(context.Background(), scopeA, orgWide); err != nil {
		t.Fatalf("org-wide note: %v", err)
	}
}

func TestReadFallsBackToPlatformAndRejectsBadIDs(t *testing.T) {
	svc, _, plat, _ := newSvc()
	plat.notes[uid(7)] = memory.PlatformNote{ID: uid(7), Title: "Vite", Body: "--host", Tags: []string{"vite"}, Audience: []string{"naokifile"}}
	plat.notes[uid(8)] = memory.PlatformNote{ID: uid(8), Title: "Assistant only", Body: "x", Audience: []string{"assistant"}}
	got, err := svc.Read(context.Background(), scopeA, uid(7))
	if err != nil || got.Scope != "platform" || got.Body != "--host" {
		t.Fatalf("platform read: %+v, %v", got, err)
	}
	for _, id := range []string{uid(8), uid(99), "not-a-uuid", "", "1; drop table"} {
		if _, err := svc.Read(context.Background(), scopeA, id); !errors.Is(err, memory.ErrNoteNotFound) {
			t.Fatalf("id %q: %v", id, err)
		}
	}
}

// ---- RecordLesson ----------------------------------------------------------

func lessonReq() interfaces.NaokifileLessonRequest {
	return interfaces.NaokifileLessonRequest{
		Scope: scopeA, JobID: uid(900), Title: "How this repository runs",
		Body: "BASE: debian\nRUN:\n- npm run dev", Anchor: "abc", Tags: []string{"node", "next"},
	}
}

func TestRecordLessonWritesAnAgentNoteWithItsProvenance(t *testing.T) {
	svc, _, _, org := newSvc()
	res, err := svc.RecordLesson(context.Background(), lessonReq())
	if err != nil || !res.Written {
		t.Fatalf("res = %+v, %v", res, err)
	}
	n := org.notes[res.NoteID]
	if n == nil || n.OrganizationID != orgA || n.RepositoryID != repo1 || n.Kind != memory.NoteLesson ||
		n.Status != memory.NoteActive || n.Origin != memory.OriginAgent || n.Trust != 100 ||
		n.Anchor != "abc" || n.CreatedByJob != uid(900) ||
		len(n.Audience) != 1 || n.Audience[0] != "naokifile" || len(n.Tags) != 2 ||
		len(n.Sources) != 1 || n.Sources[0].Kind != memory.SourceJob || n.Sources[0].RefID != uid(900) {
		t.Fatalf("stored note = %+v", n)
	}
}

func TestRecordLessonSkipsARepositoryNotLinkedToTheOrg(t *testing.T) {
	svc, _, _, org := newSvc()
	req := lessonReq()
	req.Scope = interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: repo2} // repo2 belongs to org B
	res, err := svc.RecordLesson(context.Background(), req)
	if err != nil || res.Written || res.Reason != ReasonNotLinked {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if len(org.notes) != 0 {
		t.Fatal("a cross-org note was written")
	}

	svc.links = fakeLinks{err: errors.New("db down")}
	if _, err := svc.RecordLesson(context.Background(), lessonReq()); err == nil {
		t.Fatal("a failed link check must not fall through to writing")
	}
	if len(org.notes) != 0 {
		t.Fatal("wrote without proof of the link")
	}
}

func TestRecordLessonScrubsAndRefusesWhatStaysSensitive(t *testing.T) {
	svc, _, _, org := newSvc()
	req := lessonReq()
	req.Body = "RUN:\n- curl -H 'Authorization: Bearer abcd1234efgh5678' https://x\n- export DB=hunter2hunter2"
	req.KnownSecrets = []string{"hunter2hunter2"}
	res, err := svc.RecordLesson(context.Background(), req)
	if err != nil || !res.Written {
		t.Fatalf("res = %+v, %v", res, err)
	}
	body := org.notes[res.NoteID].Body
	if strings.Contains(body, "abcd1234efgh5678") || strings.Contains(body, "hunter2hunter2") || !strings.Contains(body, memory.Redacted) {
		t.Fatalf("body not scrubbed: %q", body)
	}
}

func TestRecordLessonRefusesWhenScrubbingCannotMakeItSafe(t *testing.T) {
	svc, _, _, org := newSvc()
	svc.scrubFloor = func(string) bool { return true } // a sensitive remainder
	res, err := svc.RecordLesson(context.Background(), lessonReq())
	if err != nil || res.Written || res.Reason != ReasonSensitive || len(org.notes) != 0 {
		t.Fatalf("res = %+v, %v, notes = %d", res, err, len(org.notes))
	}
}

func TestRecordLessonSupersedesTheLiveNoteWithTheSameTitle(t *testing.T) {
	svc, _, _, org := newSvc()
	old := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "old"})
	other := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "What did not work here", Body: "x"})
	// Same title in another repo of the org and in another org: untouched.
	elsewhere := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo2, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "elsewhere"})
	foreign := org.add(memory.OrgNote{OrganizationID: orgB, RepositoryID: repo2, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "b"})

	res, err := svc.RecordLesson(context.Background(), lessonReq())
	if err != nil || !res.Written {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if org.notes[old].Status != memory.NoteArchived || org.notes[old].SupersededBy != res.NoteID {
		t.Fatalf("old note = %+v", org.notes[old])
	}
	for _, id := range []string{other, elsewhere, foreign} {
		if org.notes[id].Status != memory.NoteActive {
			t.Fatalf("note %s was archived", id)
		}
	}
}

func TestRecordLessonRetiresTheTitlesItReplaces(t *testing.T) {
	svc, _, _, org := newSvc()
	failed := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "What did not work here", Body: "x"})
	req := lessonReq()
	req.Replaces = []string{"What did not work here"}

	res, err := svc.RecordLesson(context.Background(), req)
	if err != nil || !res.Written {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if org.notes[failed].Status != memory.NoteArchived || org.notes[failed].SupersededBy != res.NoteID {
		t.Fatalf("failure note = %+v", org.notes[failed])
	}
}

func TestRecordLessonTreatsAnIdenticalNoteAsDone(t *testing.T) {
	svc, _, _, org := newSvc()
	org.createErr = memory.ErrDuplicateNote
	old := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "same"})
	res, err := svc.RecordLesson(context.Background(), lessonReq())
	if err != nil || res.Written || res.Reason != ReasonDuplicate {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if org.notes[old].Status != memory.NoteActive {
		t.Fatal("the live note was archived although nothing replaced it")
	}
}

func TestRecordLessonArchivesTheOldestLessonAtTheCap(t *testing.T) {
	svc, _, _, org := newSvc()
	var ids []string
	for i := 0; i < MaxActiveNotes; i++ {
		kind := memory.NoteLesson
		if i == 0 {
			kind = memory.NoteFact // the oldest is not a lesson: it must be kept
		}
		ids = append(ids, org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: kind, Title: fmt.Sprintf("note %d", i), Body: "b"}))
	}
	res, err := svc.RecordLesson(context.Background(), lessonReq())
	if err != nil || !res.Written {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if org.notes[ids[0]].Status != memory.NoteActive {
		t.Fatal("a non-lesson was archived")
	}
	if org.notes[ids[1]].Status != memory.NoteArchived {
		t.Fatal("the oldest lesson was kept")
	}
	if len(org.archived) != 1 {
		t.Fatalf("archived = %v", org.archived)
	}
}

func TestRecordLessonBelowTheCapArchivesNothing(t *testing.T) {
	svc, _, _, org := newSvc()
	for i := 0; i < MaxActiveNotes-1; i++ {
		org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: fmt.Sprintf("note %d", i), Body: "b"})
	}
	if _, err := svc.RecordLesson(context.Background(), lessonReq()); err != nil {
		t.Fatal(err)
	}
	if len(org.archived) != 0 {
		t.Fatalf("archived = %v", org.archived)
	}
}

func TestRecordUseOfAnInterruptedRunCountsOnlyTheUse(t *testing.T) {
	svc, _, _, org := newSvc()
	a := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "x"})
	if err := svc.RecordUse(context.Background(), scopeA, []string{a}, interfaces.NaokifileRunInterrupted); err != nil {
		t.Fatal(err)
	}
	if len(org.deltas) != 1 || org.deltas[0].Uses != 1 || org.deltas[0].Helpful != 0 || org.deltas[0].Harmful != 0 {
		t.Fatalf("deltas = %+v", org.deltas)
	}
}

func TestRecordUseBatchesDistinctOrgNotesWithOutcome(t *testing.T) {
	svc, _, _, org := newSvc()
	a := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "A note", Body: "body"})
	b := org.add(memory.OrgNote{OrganizationID: orgB, RepositoryID: repo2, Kind: memory.NoteLesson, Title: "B note", Body: "body"})
	svc.now = func() time.Time { return time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC) }
	if err := svc.RecordUse(context.Background(), scopeA, []string{a, a, b}, interfaces.NaokifileRunSucceeded); err != nil {
		t.Fatal(err)
	}
	if len(org.deltas) != 1 || org.deltas[0].NoteID != a || org.deltas[0].Uses != 1 || org.deltas[0].Helpful != 1 || org.deltas[0].Harmful != 0 {
		t.Fatalf("deltas = %+v", org.deltas)
	}
	if err := svc.RecordUse(context.Background(), scopeA, []string{a}, interfaces.NaokifileRunFailed); err != nil {
		t.Fatal(err)
	}
	if org.deltas[1].Harmful != 1 || org.deltas[1].Helpful != 0 {
		t.Fatalf("failure delta = %+v", org.deltas[1])
	}
}

func TestWantMapOnlyWhenAbsentOrOldAndDifferentHead(t *testing.T) {
	svc, _, _, org := newSvc()
	svc.now = func() time.Time { return time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC) }
	want, err := svc.WantMap(context.Background(), scopeA, "new")
	if err != nil || !want {
		t.Fatalf("absent = %v, %v", want, err)
	}
	id := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteMap, Title: "Repository map", Body: "body", Anchor: "old", CreatedAt: svc.now().Add(-15 * 24 * time.Hour)})
	want, err = svc.WantMap(context.Background(), scopeA, "new")
	if err != nil || !want {
		t.Fatalf("old different = %v, %v", want, err)
	}
	org.notes[id].CreatedAt = svc.now().Add(-13 * 24 * time.Hour)
	want, _ = svc.WantMap(context.Background(), scopeA, "new")
	if want {
		t.Fatal("recent different map wanted")
	}
	want, _ = svc.WantMap(context.Background(), scopeA, "old")
	if want {
		t.Fatal("same-head map wanted")
	}
}

func TestRecordRepositoryMapWritesMapAndRepoDocs(t *testing.T) {
	svc, _, _, org := newSvc()
	old := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteMap, Title: "Repository map", Body: "old map"})
	res, err := svc.RecordRepositoryMap(context.Background(), interfaces.NaokifileRepositoryMapRequest{Scope: scopeA, JobID: uid(9), Map: "new map", RepoDocsSummary: "repo docs", Anchor: "head", Tags: []string{"general"}})
	if err != nil || !res.Map.Written || !res.RepoDoc.Written {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if org.notes[old].Status != memory.NoteArchived || org.notes[old].SupersededBy != res.Map.NoteID {
		t.Fatalf("old map = %+v", org.notes[old])
	}
	if got := org.notes[res.Map.NoteID]; got.Kind != memory.NoteMap || got.Anchor != "head" || got.Trust != 100 {
		t.Fatalf("map = %+v", got)
	}
	if got := org.notes[res.RepoDoc.NoteID]; got.Kind != memory.NoteFact || got.Origin != memory.OriginRepoDoc || got.Trust != 50 {
		t.Fatalf("docs = %+v", got)
	}
}

func TestRecordLessonRejectsIncompleteRequests(t *testing.T) {
	svc, _, _, org := newSvc()
	for name, mutate := range map[string]func(*interfaces.NaokifileLessonRequest){
		"no org":   func(r *interfaces.NaokifileLessonRequest) { r.Scope.OrganizationID = "" },
		"no repo":  func(r *interfaces.NaokifileLessonRequest) { r.Scope.RepositoryID = "" },
		"no job":   func(r *interfaces.NaokifileLessonRequest) { r.JobID = "" },
		"no body":  func(r *interfaces.NaokifileLessonRequest) { r.Body = " " },
		"no title": func(r *interfaces.NaokifileLessonRequest) { r.Title = "" },
	} {
		req := lessonReq()
		mutate(&req)
		res, err := svc.RecordLesson(context.Background(), req)
		if err != nil || res.Written || res.Reason != ReasonIncomplete {
			t.Fatalf("%s: res = %+v, %v", name, res, err)
		}
	}
	if len(org.notes) != 0 {
		t.Fatal("wrote an incomplete lesson")
	}
}
