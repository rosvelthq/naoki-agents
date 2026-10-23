package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	memoryprompt "naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/sessionmemory"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/vcs"
)

var (
	memOrg     = memorytest.ID(1)
	memOther   = memorytest.ID(2)
	memProject = memorytest.ID(10)
	memRepo    = memorytest.ID(20)
	memAccount = memorytest.ID(30)
)

func linksTo(repoID, name string) *testutil.MockVCSRepositoryLinkRepository {
	return &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Repository: vcs.Repository{ID: repoID, FullName: name}}}, nil
		},
	}
}

func TestSystemPromptWithoutMemoryIsUnchanged(t *testing.T) {
	r := Runtime{Links: linksTo(memRepo, "acme/api")}
	got := r.SystemPrompt(context.Background(), memAccount, memOrg, memProject, "ticket")
	want := BuildSystemPrompt([]string{`acme/api (branch main, workspace name usually "api")`}, "")
	if got != want {
		t.Fatalf("prompt changed without memory:\n%s", got)
	}
}

func TestSystemPromptAddsPreferencesAndProjectMemory(t *testing.T) {
	ctx := context.Background()
	users := memorytest.NewUserNotes()
	if err := users.UpsertProfile(ctx, memAccount, memory.KeyAddress, "FORMAL", memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	notes := memorytest.NewOrgNotes()
	notes.Put(memory.OrgNote{
		OrganizationID: memOrg, RepositoryID: memRepo, Kind: memory.NoteMap, Status: memory.NoteActive,
		Origin: memory.OriginAgent, Title: "Map", Body: "cmd/server is the entry point", ContentHash: "m",
	})
	notes.Put(memory.OrgNote{
		OrganizationID: memOther, RepositoryID: memRepo, Kind: memory.NoteMap, Status: memory.NoteActive,
		Origin: memory.OriginAgent, Title: "Map", Body: "OTHER ORG MAP", ContentHash: "m",
	})
	r := Runtime{
		Links:         linksTo(memRepo, "acme/api"),
		UserMemory:    usermemory.NewService(users),
		SessionMemory: sessionmemory.NewService(notes, &memorytest.PlatformNotes{}),
	}
	got := r.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket")
	for _, want := range []string{
		"naoki_ask_user (kind=confirm)",
		"How to talk to this person", "address: formal",
		"## Project memory", "### acme/api", "cmd/server is the entry point",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "OTHER ORG MAP") {
		t.Fatal("another org's map reached the session prompt")
	}
	if strings.Count(got, memoryprompt.MemoryOnDemandRule) != 1 {
		t.Fatalf("missing the profile rule in:\n%s", got)
	}
}

func TestSystemPromptAddsMemoryRuleOnlyWhenMemoryIsAvailable(t *testing.T) {
	ctx := context.Background()
	without := Runtime{Links: linksTo(memRepo, "acme/api")}
	if got := without.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket"); strings.Contains(got, memoryprompt.MemoryOnDemandRule) {
		t.Fatalf("memory rule without memory:\n%s", got)
	}
	// Wired but empty, or failing: nothing to check, so no rule either.
	empty := Runtime{Links: linksTo(memRepo, "acme/api"), SessionMemory: sessionmemory.NewService(memorytest.NewOrgNotes(), &memorytest.PlatformNotes{})}
	if got := empty.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket"); strings.Contains(got, memoryprompt.MemoryOnDemandRule) {
		t.Fatalf("memory rule with empty memory:\n%s", got)
	}
	failing := memorytest.NewOrgNotes()
	failing.Err = errors.New("down")
	empty.SessionMemory = sessionmemory.NewService(failing, &memorytest.PlatformNotes{})
	if got := empty.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket"); strings.Contains(got, memoryprompt.MemoryOnDemandRule) {
		t.Fatalf("memory rule with failing memory:\n%s", got)
	}

	notes := memorytest.NewOrgNotes()
	notes.Put(memory.OrgNote{
		OrganizationID: memOrg, RepositoryID: memRepo, Kind: memory.NoteFact, Status: memory.NoteActive,
		Origin: memory.OriginAgent, Title: "Conventions", Body: "keep Go formatting", ContentHash: "p",
		Tags: []string{"profile:conventions"},
	})
	wired := Runtime{Links: linksTo(memRepo, "acme/api"), SessionMemory: sessionmemory.NewService(notes, &memorytest.PlatformNotes{})}
	got := wired.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket")
	if strings.Count(got, memoryprompt.MemoryOnDemandRule) != 1 || !strings.Contains(got, "] Conventions (acme/api)") {
		t.Fatalf("wired memory prompt:\n%s", got)
	}
}

func TestSystemPromptSurvivesMemoryFailures(t *testing.T) {
	users := memorytest.NewUserNotes()
	users.Err = errors.New("down")
	notes := memorytest.NewOrgNotes()
	notes.Err = errors.New("down")
	r := Runtime{
		Links:         linksTo(memRepo, "acme/api"),
		UserMemory:    usermemory.NewService(users),
		SessionMemory: sessionmemory.NewService(notes, &memorytest.PlatformNotes{}),
	}
	got := r.SystemPrompt(context.Background(), memAccount, memOrg, memProject, "ticket")
	if !strings.Contains(got, "acme/api") || strings.Contains(got, "## Project memory") || strings.Contains(got, "How to talk to this person") {
		t.Fatalf("prompt = %s", got)
	}
}

func TestSystemPromptSkipsProjectMemoryWhenTheRepositoriesAreUnknown(t *testing.T) {
	notes := memorytest.NewOrgNotes()
	notes.Put(memory.OrgNote{
		OrganizationID: memOrg, Kind: memory.NoteLesson, Status: memory.NoteActive,
		Origin: memory.OriginAgent, Title: "Org lesson", Body: "b", ContentHash: "l",
	})
	r := Runtime{
		Links: &testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return nil, errors.New("down")
			},
		},
		SessionMemory: sessionmemory.NewService(notes, &memorytest.PlatformNotes{}),
	}
	if got := r.SystemPrompt(context.Background(), memAccount, memOrg, memProject, "ticket"); strings.Contains(got, "Org lesson") {
		t.Fatalf("memory section without knowing the repositories:\n%s", got)
	}
	// No project: no project memory either.
	r.Links = linksTo(memRepo, "acme/api")
	if got := r.SystemPrompt(context.Background(), memAccount, memOrg, "", "ticket"); strings.Contains(got, "Project memory") {
		t.Fatalf("memory section without a project:\n%s", got)
	}
}
