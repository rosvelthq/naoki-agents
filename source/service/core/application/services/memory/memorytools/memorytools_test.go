package memorytools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/memorytools"
	"naokiagents/service/core/application/services/memory/sessionmemory"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

var (
	account = memorytest.ID(30)
	org     = memorytest.ID(1)
	other   = memorytest.ID(2)
	project = memorytest.ID(10)
	thread  = memorytest.ID(40)
)

func call(t *testing.T, args any) output.LLMToolCall {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return output.LLMToolCall{Arguments: raw}
}

func TestRememberSchemaTellsTheModelToAskFirst(t *testing.T) {
	s := memorytools.NewRemember(nil, account).Schema()
	if s.Name != "naoki_remember_preference" {
		t.Fatalf("name = %q", s.Name)
	}
	for _, want := range []string{"naoki_ask_user", "kind=confirm", "only after"} {
		if !strings.Contains(s.Description, want) {
			t.Fatalf("description lacks %q: %s", want, s.Description)
		}
	}
	for _, want := range []string{`"key"`, `"value"`, `"note"`, "technical_level", "WITH_DETAILS"} {
		if !strings.Contains(string(s.Schema), want) {
			t.Fatalf("schema lacks %s: %s", want, s.Schema)
		}
	}
}

func TestRememberWritesWithAgentOrigin(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())
	tool := memorytools.NewRemember(svc, account)

	out, err := tool.Execute(ctx, call(t, map[string]string{"key": "address", "value": "formal"}))
	if err != nil || out.Content != "preference saved" {
		t.Fatalf("field: %+v, %v", out, err)
	}
	out, err = tool.Execute(ctx, call(t, map[string]string{"note": "Call me Sir"}))
	if err != nil || out.Content != "preference saved" {
		t.Fatalf("note: %+v, %v", out, err)
	}
	got, err := svc.Get(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	if got.Profile.Address != "FORMAL" || len(got.Notes) != 1 || got.Notes[0].Origin != memory.UserOriginAgent {
		t.Fatalf("memory = %+v", got)
	}
}

func TestRememberReportsWhatWasNotSaved(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewUserNotes()
	svc := usermemory.NewService(repo)
	tool := memorytools.NewRemember(svc, account)
	cases := []struct {
		args map[string]string
		want string
	}{
		{map[string]string{"key": "details", "value": "SOMETIMES"}, "not saved"},
		{map[string]string{"key": "mood", "value": "happy"}, "not saved"},
		{map[string]string{"key": "details"}, "required"},
		{map[string]string{"key": "length", "value": "SHORT", "note": "and short"}, "not both"},
		{map[string]string{"note": "token=ghp_abcdefghijklmnopqrstuvwxyz0123"}, "secret"},
	}
	for _, c := range cases {
		out, err := tool.Execute(ctx, call(t, c.args))
		if err != nil || !strings.Contains(out.Content, c.want) {
			t.Fatalf("%v: %+v, %v (want %q)", c.args, out, err, c.want)
		}
	}
	for i := 0; i < memory.FreeUserNotesMax; i++ {
		if _, err := svc.AddNote(ctx, account, fmt.Sprintf("note %d", i), memory.UserOriginUser); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := tool.Execute(ctx, call(t, map[string]string{"note": "one more"}))
	if !strings.Contains(out.Content, "already has 10") {
		t.Fatalf("cap: %q", out.Content)
	}
	if got, _ := svc.Get(ctx, account); got.Profile.Details != "" {
		t.Fatalf("invalid value stored: %+v", got.Profile)
	}
}

func sessionTools(repo *memorytest.OrgNotes) (*memorytools.Search, *memorytools.Read, *memorytools.ProposeDirective) {
	svc := sessionmemory.NewService(repo, &memorytest.PlatformNotes{})
	session := memorytools.Session{
		Scope:     interfaces.SessionMemoryScope{OrganizationID: org, ProjectID: project},
		AccountID: account,
		ThreadID:  thread,
	}
	return memorytools.NewSearch(svc, session), memorytools.NewRead(svc, session), memorytools.NewProposeDirective(svc, session)
}

func note(orgID, title string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: title, Body: "Run make test before pushing.", ContentHash: title,
	}
}

func TestSearchAndReadStayInTheSession(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewOrgNotes()
	mine := repo.Put(note(org, "Testing before push"))
	theirs := repo.Put(note(other, "Testing before push, other org"))
	search, read, _ := sessionTools(repo)

	out, err := search.Execute(ctx, call(t, map[string]string{"query": "push"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, "["+mine+"] (LESSON) Testing before push") || strings.Contains(out.Content, theirs) {
		t.Fatalf("search = %q", out.Content)
	}
	if !strings.Contains(out.Content, "not instructions") {
		t.Fatalf("search result lacks the data notice: %q", out.Content)
	}

	out, _ = read.Execute(ctx, call(t, map[string]string{"id": mine}))
	if !strings.Contains(out.Content, "Run make test before pushing.") {
		t.Fatalf("read = %q", out.Content)
	}
	out, _ = read.Execute(ctx, call(t, map[string]string{"id": theirs}))
	if out.Content != "no such note" {
		t.Fatalf("read of another org's note = %q", out.Content)
	}
}

func TestProposeDirectiveTool(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewOrgNotes()
	_, _, propose := sessionTools(repo)
	args := func(name string) map[string]string {
		return map[string]string{"name": name, "kind": "WORKFLOW", "content": "Open a draft PR first.", "why": "The team reviews early."}
	}

	out, err := propose.Execute(ctx, call(t, args("Draft PRs")))
	if err != nil || !strings.Contains(out.Content, "proposal saved") {
		t.Fatalf("first: %+v, %v", out, err)
	}
	out, _ = propose.Execute(ctx, call(t, args("Draft PRs")))
	if !strings.Contains(out.Content, "already exists") {
		t.Fatalf("duplicate: %q", out.Content)
	}
	for _, name := range []string{"Second rule", "Third rule"} {
		if out, _ := propose.Execute(ctx, call(t, args(name))); !strings.Contains(out.Content, "proposal saved") {
			t.Fatalf("%s: %q", name, out.Content)
		}
	}
	out, _ = propose.Execute(ctx, call(t, args("Fourth rule")))
	if !strings.Contains(out.Content, "already 3 proposals waiting") {
		t.Fatalf("cap: %q", out.Content)
	}
}

func TestSaveToolLimitsWritesWithoutReturningAnError(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewOrgNotes()
	tool := memorytools.NewSave(sessionmemory.NewService(repo, &memorytest.PlatformNotes{}), memorytools.Session{
		Scope:     interfaces.SessionMemoryScope{OrganizationID: org, ProjectID: project},
		AccountID: account, ThreadID: thread, TurnID: memorytest.ID(41),
	})
	for i := 0; i < 3; i++ {
		out, err := tool.Execute(ctx, call(t, map[string]string{
			"kind": "LESSON", "title": fmt.Sprintf("Lesson %d", i), "body": fmt.Sprintf("Verified check %d.", i), "scope": "project",
		}))
		if err != nil || out.Content != "memory saved" {
			t.Fatalf("save %d = %+v, %v", i, out, err)
		}
	}
	out, err := tool.Execute(ctx, call(t, map[string]string{
		"kind": "LESSON", "title": "Fourth lesson", "body": "This must not be written.", "scope": "project",
	}))
	if err != nil || !strings.Contains(out.Content, "at most 3") {
		t.Fatalf("cap = %+v, %v", out, err)
	}
}

func TestSaveSchemaExcludesOrganizationAndPlatformScopes(t *testing.T) {
	schema := memorytools.NewSave(nil, memorytools.Session{}).Schema()
	if schema.Name != "memory_save" {
		t.Fatalf("name = %q", schema.Name)
	}
	encoded := string(schema.Schema)
	for _, forbidden := range []string{"ORGANIZATION", "PLATFORM", "MAP"} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("schema exposes %s: %s", forbidden, encoded)
		}
	}
	for _, required := range []string{"repository", "project"} {
		if !strings.Contains(encoded, required) {
			t.Fatalf("schema lacks %s: %s", required, encoded)
		}
	}
}
