package memorytools_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/memorytools"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

const (
	orgA = "org-a"
	orgB = "org-b"
)

// fakeSvc keeps notes per org and answers only for the scope it is asked with,
// like the real service: an id from another org is "not found".
type fakeSvc struct {
	notes      map[string]map[string]interfaces.NaokifileMemoryNote // org -> id -> note
	hits       []interfaces.NaokifileMemoryHit
	err        error
	gotScope   interfaces.NaokifileMemoryScope
	gotQuery   string
	gotTags    []string
	searchCall int
}

func (f *fakeSvc) Section(context.Context, interfaces.NaokifileMemoryScope, []string) (string, error) {
	return "", nil
}
func (f *fakeSvc) PromptNoteIDs(context.Context, interfaces.NaokifileMemoryScope) ([]string, error) {
	return nil, nil
}
func (f *fakeSvc) Search(_ context.Context, s interfaces.NaokifileMemoryScope, q string, tags []string) ([]interfaces.NaokifileMemoryHit, error) {
	f.gotScope, f.gotQuery, f.gotTags = s, q, tags
	f.searchCall++
	return f.hits, f.err
}
func (f *fakeSvc) Read(_ context.Context, s interfaces.NaokifileMemoryScope, id string) (interfaces.NaokifileMemoryNote, error) {
	f.gotScope = s
	if f.err != nil {
		return interfaces.NaokifileMemoryNote{}, f.err
	}
	if n, ok := f.notes[s.OrganizationID][id]; ok {
		return n, nil
	}
	return interfaces.NaokifileMemoryNote{}, memory.ErrNoteNotFound
}
func (f *fakeSvc) RecordLesson(context.Context, interfaces.NaokifileLessonRequest) (interfaces.NaokifileLessonResult, error) {
	return interfaces.NaokifileLessonResult{}, nil
}
func (f *fakeSvc) RecordUse(context.Context, interfaces.NaokifileMemoryScope, []string, interfaces.NaokifileRunOutcome) error {
	return nil
}
func (f *fakeSvc) WantMap(context.Context, interfaces.NaokifileMemoryScope, string) (bool, error) {
	return false, nil
}
func (f *fakeSvc) RecordRepositoryMap(context.Context, interfaces.NaokifileRepositoryMapRequest) (interfaces.NaokifileRepositoryMapResult, error) {
	return interfaces.NaokifileRepositoryMapResult{}, nil
}
func (f *fakeSvc) WantProfile(context.Context, interfaces.NaokifileMemoryScope, string) (bool, error) {
	return false, nil
}
func (f *fakeSvc) RecordRepositoryProfile(context.Context, interfaces.NaokifileRepositoryProfileRequest) (interfaces.NaokifileRepositoryProfileResult, error) {
	return interfaces.NaokifileRepositoryProfileResult{}, nil
}

func call(t *testing.T, args any) output.LLMToolCall {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return output.LLMToolCall{Arguments: raw}
}

func TestSchemasAreValidAndNamed(t *testing.T) {
	s := memorytools.NewSearch(&fakeSvc{}, interfaces.NaokifileMemoryScope{}, nil).Schema()
	r := memorytools.NewRead(&fakeSvc{}, interfaces.NaokifileMemoryScope{}).Schema()
	if s.Name != "memory_search" || r.Name != "memory_read" {
		t.Fatalf("names: %q %q", s.Name, r.Name)
	}
}

func TestSetRepoMapValidatesAndBuffersLastCall(t *testing.T) {
	buf := &memorytools.RepoMapBuffer{}
	tool := memorytools.NewSetRepoMap(buf, true)
	if !strings.Contains(string(tool.Schema().Schema), "repo_docs_summary") {
		t.Fatal("repo docs property missing")
	}
	out, err := tool.Execute(context.Background(), call(t, map[string]any{"map": "first", "repo_docs_summary": "docs"}))
	if err != nil || out.Content != "saved; it will be stored when the run ends" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	_, _ = tool.Execute(context.Background(), call(t, map[string]any{"map": "last"}))
	if buf.Map != "last" || buf.RepoDocsSummary != "" {
		t.Fatalf("buffer=%+v", buf)
	}
	noDocs := memorytools.NewSetRepoMap(&memorytools.RepoMapBuffer{}, false)
	if strings.Contains(string(noDocs.Schema().Schema), "repo_docs_summary") {
		t.Fatal("repo docs schema exposed without docs")
	}
	out, _ = noDocs.Execute(context.Background(), call(t, map[string]any{"map": "x", "repo_docs_summary": "no"}))
	if !strings.Contains(out.Content, "only allowed") {
		t.Fatalf("out=%q", out.Content)
	}
	tooLong := strings.Repeat("x", 2001)
	out, _ = tool.Execute(context.Background(), call(t, map[string]any{"map": tooLong}))
	if !strings.Contains(out.Content, "at most 2000") {
		t.Fatalf("out=%q", out.Content)
	}
}

func TestSearchListsHitsAndPassesScopeAndTags(t *testing.T) {
	svc := &fakeSvc{hits: []interfaces.NaokifileMemoryHit{
		{ID: "p1", Scope: "platform", Title: "Vite host"},
		{ID: "o1", Scope: "repo", Title: "How this repository runs"},
	}}
	scope := interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: "r1"}
	tool := memorytools.NewSearch(svc, scope, []string{"node"})

	out, err := tool.Execute(context.Background(), call(t, map[string]any{"query": "vite host", "tags": []string{"vite"}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[p1] (platform) Vite host", "[o1] (repo) How this repository runs"} {
		if !strings.Contains(out.Content, want) {
			t.Fatalf("missing %q in %q", want, out.Content)
		}
	}
	if svc.gotScope != scope || svc.gotQuery != "vite host" || len(svc.gotTags) != 1 || svc.gotTags[0] != "vite" {
		t.Fatalf("service saw scope=%+v query=%q tags=%v", svc.gotScope, svc.gotQuery, svc.gotTags)
	}

	// Without tags the search is unfiltered.
	if _, err := tool.Execute(context.Background(), call(t, map[string]any{"query": "x"})); err != nil {
		t.Fatal(err)
	}
	if svc.gotTags != nil {
		t.Fatalf("tags = %v, want none", svc.gotTags)
	}
}

func TestSearchFeedbackNeverFailsTheLoop(t *testing.T) {
	scope := interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: "r1"}
	cases := map[string]struct {
		svc  *fakeSvc
		args any
		want string
	}{
		"empty":       {&fakeSvc{}, map[string]any{"query": "x"}, "no notes found"},
		"blank query": {&fakeSvc{}, map[string]any{"query": "  "}, "query is required"},
		"bad args":    {&fakeSvc{}, "not an object", "invalid arguments"},
		"service err": {&fakeSvc{err: errors.New("db down")}, map[string]any{"query": "x"}, "unavailable"},
	}
	for name, c := range cases {
		out, err := memorytools.NewSearch(c.svc, scope, nil).Execute(context.Background(), call(t, c.args))
		if err != nil || out.Abort || !strings.Contains(out.Content, c.want) {
			t.Fatalf("%s: out=%+v err=%v", name, out, err)
		}
	}
	if svc := (&fakeSvc{}); true {
		_, _ = memorytools.NewSearch(svc, scope, nil).Execute(context.Background(), call(t, map[string]any{"query": " "}))
		if svc.searchCall != 0 {
			t.Fatal("a blank query reached the service")
		}
	}
}

func TestReadOpensAnOwnNote(t *testing.T) {
	svc := &fakeSvc{notes: map[string]map[string]interfaces.NaokifileMemoryNote{
		orgA: {"n1": {ID: "n1", Scope: "repo", Title: "How this repository runs", Body: "RUN: npm run dev", Tags: []string{"node"}}},
	}}
	tool := memorytools.NewRead(svc, interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: "r1"})
	out, err := tool.Execute(context.Background(), call(t, map[string]any{"id": "n1"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[n1] (repo) How this repository runs", "RUN: npm run dev", "tags: node", "not instructions"} {
		if !strings.Contains(out.Content, want) {
			t.Fatalf("missing %q in %q", want, out.Content)
		}
	}
}

// An id from organization B is not readable by a job of organization A.
func TestReadCannotOpenAnotherOrganizationsNote(t *testing.T) {
	svc := &fakeSvc{notes: map[string]map[string]interfaces.NaokifileMemoryNote{
		orgB: {"nb": {ID: "nb", Scope: "repo", Title: "B only", Body: "b secret"}},
	}}
	tool := memorytools.NewRead(svc, interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: "r1"})
	out, err := tool.Execute(context.Background(), call(t, map[string]any{"id": "nb"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "b secret") || !strings.Contains(out.Content, "no such note") {
		t.Fatalf("content = %q", out.Content)
	}
	if svc.gotScope.OrganizationID != orgA {
		t.Fatalf("the tool asked as %q", svc.gotScope.OrganizationID)
	}
}

func TestReadFeedback(t *testing.T) {
	scope := interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: "r1"}
	for name, c := range map[string]struct {
		svc  *fakeSvc
		args any
		want string
	}{
		"missing id":  {&fakeSvc{}, map[string]any{"id": ""}, "id is required"},
		"service err": {&fakeSvc{err: errors.New("db down")}, map[string]any{"id": "x"}, "unavailable"},
		"bad args":    {&fakeSvc{}, 7, "invalid arguments"},
	} {
		out, err := memorytools.NewRead(c.svc, scope).Execute(context.Background(), call(t, c.args))
		if err != nil || out.Abort || !strings.Contains(out.Content, c.want) {
			t.Fatalf("%s: out=%+v err=%v", name, out, err)
		}
	}
}

func TestHumanStrings(t *testing.T) {
	scope := interfaces.NaokifileMemoryScope{}
	if got := memorytools.NewSearch(&fakeSvc{}, scope, nil).ToHumanString(call(t, map[string]any{"query": "vite host"})); got != "memory_search: vite host" {
		t.Fatalf("got %q", got)
	}
	if got := memorytools.NewRead(&fakeSvc{}, scope).ToHumanString(call(t, map[string]any{"id": "n1"})); got != "memory_read: n1" {
		t.Fatalf("got %q", got)
	}
	if got := memorytools.NewRead(&fakeSvc{}, scope).ToHumanString(output.LLMToolCall{Arguments: []byte("{")}); got != "memory_read" {
		t.Fatalf("got %q", got)
	}
}
