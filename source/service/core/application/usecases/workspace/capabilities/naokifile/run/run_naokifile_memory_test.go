package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/unit"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type fakeExec struct {
	stdout string
	exit   int
	err    error
	argv   []string
}

func (f *fakeExec) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	f.argv = argv
	return unit.Result{Stdout: f.stdout, ExitCode: f.exit}, f.err
}

type fakeMemory struct {
	section    string
	sectionErr error
	req        interfaces.NaokifileLessonRequest
	lessons    int
	lessonErr  error
	scope      interfaces.NaokifileMemoryScope
	tags       []string

	wantProfile func(head string) (bool, error)
	wantHeads   []string
	profileReq  *interfaces.NaokifileRepositoryProfileRequest
	profileRes  interfaces.NaokifileRepositoryProfileResult
	profileErr  error
}

func (f *fakeMemory) Section(_ context.Context, s interfaces.NaokifileMemoryScope, tags []string) (string, error) {
	f.scope, f.tags = s, tags
	return f.section, f.sectionErr
}
func (f *fakeMemory) PromptNoteIDs(context.Context, interfaces.NaokifileMemoryScope) ([]string, error) {
	return nil, nil
}
func (f *fakeMemory) Search(context.Context, interfaces.NaokifileMemoryScope, string, []string) ([]interfaces.NaokifileMemoryHit, error) {
	return nil, nil
}
func (f *fakeMemory) Read(context.Context, interfaces.NaokifileMemoryScope, string) (interfaces.NaokifileMemoryNote, error) {
	return interfaces.NaokifileMemoryNote{}, nil
}
func (f *fakeMemory) RecordLesson(_ context.Context, r interfaces.NaokifileLessonRequest) (interfaces.NaokifileLessonResult, error) {
	f.req = r
	f.lessons++
	return interfaces.NaokifileLessonResult{Written: f.lessonErr == nil, NoteID: "n1"}, f.lessonErr
}
func (f *fakeMemory) RecordUse(context.Context, interfaces.NaokifileMemoryScope, []string, interfaces.NaokifileRunOutcome) error {
	return nil
}
func (f *fakeMemory) WantMap(context.Context, interfaces.NaokifileMemoryScope, string) (bool, error) {
	return false, nil
}
func (f *fakeMemory) RecordRepositoryMap(context.Context, interfaces.NaokifileRepositoryMapRequest) (interfaces.NaokifileRepositoryMapResult, error) {
	return interfaces.NaokifileRepositoryMapResult{}, nil
}
func (f *fakeMemory) WantProfile(_ context.Context, _ interfaces.NaokifileMemoryScope, head string) (bool, error) {
	f.wantHeads = append(f.wantHeads, head)
	if f.wantProfile == nil {
		return false, nil
	}
	return f.wantProfile(head)
}
func (f *fakeMemory) RecordRepositoryProfile(_ context.Context, r interfaces.NaokifileRepositoryProfileRequest) (interfaces.NaokifileRepositoryProfileResult, error) {
	f.profileReq = &r
	return f.profileRes, f.profileErr
}

type fakeParser struct {
	nf  naokifile.Naokifile
	err error
}

func (f fakeParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{Naokifile: f.nf}, f.err
}
func (fakeParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

func newState() *agenthelpers.LoopState {
	return agenthelpers.NewLoopState("repo", "repo", output.Discard, nil, 3, nil)
}

func TestMemoryIsOffWithoutAServiceOrAnOrganization(t *testing.T) {
	env := &fakeExec{}
	u := &UseCase{}
	if m := u.startMemory(context.Background(), Command{OrganizationID: "org", RepoID: "r", JobID: "j"}, output.Discard, env); m != nil {
		t.Fatal("memory on without a service")
	}
	u.memory = &fakeMemory{}
	if m := u.startMemory(context.Background(), Command{RepoID: "r", JobID: "j"}, output.Discard, env); m != nil {
		t.Fatal("memory on without an organization")
	}
	if env.argv != nil {
		t.Fatal("listed the repository although memory is off")
	}

	// A nil run is inert: the agent behaves as before.
	var off *memoryRun
	if off.section(context.Background()) != "" || off.tools() != nil {
		t.Fatal("nil memory run must add nothing")
	}
	u.recordSuccess(context.Background(), off, newState())
	u.recordFailure(context.Background(), off, newState())
}

func TestStartMemoryScopesToTheJobAndDetectsTagsFromTheListing(t *testing.T) {
	mem := &fakeMemory{section: "Memory (notes...)\n"}
	u := &UseCase{memory: mem}
	env := &fakeExec{stdout: "./package.json\n./pnpm-lock.yaml\n./next.config.mjs\n./src/app/page.tsx\n"}

	m := u.startMemory(context.Background(), Command{OrganizationID: "org-1", RepoID: "repo-1", JobID: "job-1"}, output.Discard, env)
	if m == nil {
		t.Fatal("memory off")
	}
	if got := strings.Join(m.tags, ","); got != "next,node,pnpm" {
		t.Fatalf("tags = %s", got)
	}
	if got := m.section(context.Background()); got != "\nMemory (notes...)\n" {
		t.Fatalf("section = %q", got)
	}
	if mem.scope.OrganizationID != "org-1" || mem.scope.RepositoryID != "repo-1" {
		t.Fatalf("scope = %+v", mem.scope)
	}
	if len(m.tools()) != 2 {
		t.Fatalf("tools = %d", len(m.tools()))
	}
	if !strings.Contains(strings.Join(env.argv, " "), "/workspace") {
		t.Fatalf("listing ran %v", env.argv)
	}
}

func TestMemoryFailuresNeverStopTheRun(t *testing.T) {
	mem := &fakeMemory{sectionErr: errors.New("db down"), lessonErr: errors.New("db down")}
	u := &UseCase{memory: mem, parser: fakeParser{err: errors.New("bad")}}
	m := u.startMemory(context.Background(), Command{OrganizationID: "o", RepoID: "r", JobID: "j"}, output.Discard, &fakeExec{err: errors.New("exec")})
	if m == nil || len(m.tags) != 0 {
		t.Fatalf("listing failure must leave memory on with no tags: %+v", m)
	}
	if got := m.section(context.Background()); got != "" {
		t.Fatalf("section = %q", got)
	}
	st := newState()
	st.RecordFailure("smoke: x")
	u.recordFailure(context.Background(), m, st) // service error: logged, not returned
	u.recordSuccess(context.Background(), m, st) // unreadable final file: no lesson
	if mem.lessons != 1 {
		t.Fatalf("lessons attempted = %d, want 1 (the failure one)", mem.lessons)
	}
}

func TestRecordSuccessBuildsHowItRunsFromTheFinalNaokifile(t *testing.T) {
	mem := &fakeMemory{}
	run := func(c string) naokifile.Action { return naokifile.Action{Kind: naokifile.ActionRun, Run: c} }
	u := &UseCase{memory: mem, parser: fakeParser{nf: naokifile.Naokifile{
		Image: naokifile.Image{Base: "debian:12-slim", Ports: []string{"3000"}, Build: naokifile.Script{run("apt-get install -y curl")}},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			"SETUP": {run("make deps")}, "RUN": {run("make serve")},
		}},
	}}}
	m := u.startMemory(context.Background(), Command{OrganizationID: "org", RepoID: "repo", JobID: "job"}, output.Discard, &fakeExec{stdout: "./go.mod\n"})
	st := newState()
	st.RecordFailure("first")
	st.RecordFailure("second")
	st.RecordCanonical([]byte("final naokifile"))

	u.recordSuccess(context.Background(), m, st)

	r := mem.req
	if r.Title != "How this repository runs" || r.JobID != "job" || r.Scope.OrganizationID != "org" || r.Scope.RepositoryID != "repo" {
		t.Fatalf("request = %+v", r)
	}
	for _, want := range []string{"BASE: debian:12-slim", "PORTS: 3000", "- apt-get install -y curl", "- make deps", "- make serve", "- second", "- first"} {
		if !strings.Contains(r.Body, want) {
			t.Fatalf("body lacks %q:\n%s", want, r.Body)
		}
	}
	if strings.Index(r.Body, "- second") > strings.Index(r.Body, "- first") {
		t.Fatal("failures must be most recent first")
	}
	if len(r.Anchor) != 64 || len(r.Tags) != 1 || r.Tags[0] != "go" {
		t.Fatalf("anchor=%q tags=%v", r.Anchor, r.Tags)
	}
}

func TestRecordFailureWritesOnlyWhenSomethingWasTried(t *testing.T) {
	mem := &fakeMemory{}
	u := &UseCase{memory: mem, parser: fakeParser{}}
	m := u.startMemory(context.Background(), Command{OrganizationID: "o", RepoID: "r", JobID: "j"}, output.Discard, &fakeExec{})

	u.recordFailure(context.Background(), m, newState())
	if mem.lessons != 0 {
		t.Fatal("a lesson with nothing to say was written")
	}

	st := newState()
	for i := 0; i < 7; i++ {
		st.RecordFailure("attempt " + string(rune('a'+i)))
	}
	u.recordFailure(context.Background(), m, st)
	if mem.req.Title != "What did not work here" || strings.Count(mem.req.Body, "- attempt") != 5 {
		t.Fatalf("request = %+v", mem.req)
	}
	if !strings.Contains(mem.req.Body, "- attempt g") || strings.Contains(mem.req.Body, "- attempt a\n") {
		t.Fatalf("not the most recent five:\n%s", mem.req.Body)
	}
	if mem.req.Anchor != "" {
		t.Fatalf("anchor = %q for a run that never committed", mem.req.Anchor)
	}
}
