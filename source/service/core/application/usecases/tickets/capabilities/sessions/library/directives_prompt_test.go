package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/sessionmemory"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/application/services/sessionagent"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/vcs"
)

func sessionDirectiveLoader(repo *testutil.MockOrgDirectiveRepository) DirectiveLoader {
	resolver := promptresolver.NewService(nil, nil, repo)
	return func(ctx context.Context, projectID string, repoLinkIDs []string) (string, error) {
		return resolver.ResolveDirectives(ctx, promptresolver.Input{
			ProjectID: projectID, RepoLinkIDs: repoLinkIDs, JobKind: sessionagent.SessionJobKind,
		})
	}
}

func TestSystemPromptWithoutDirectivesIsByteIdentical(t *testing.T) {
	ctx := context.Background()
	for _, withMemory := range []bool{false, true} {
		r := Runtime{Links: linksTo(memRepo, "acme/api")}
		if withMemory {
			notes := memorytest.NewOrgNotes()
			notes.Put(memory.OrgNote{
				OrganizationID: memOrg, RepositoryID: memRepo, Kind: memory.NoteMap, Status: memory.NoteActive,
				Origin: memory.OriginAgent, Title: "Map", Body: "cmd/server is the entry point", ContentHash: "m",
			})
			r.UserMemory = usermemory.NewService(memorytest.NewUserNotes())
			r.SessionMemory = sessionmemory.NewService(notes, &memorytest.PlatformNotes{})
		}
		want := r.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket")
		for _, loadErr := range []error{nil, errors.New("unavailable")} {
			r.Directives = sessionDirectiveLoader(&testutil.MockOrgDirectiveRepository{
				ListByOrganizationFn: func(context.Context) ([]organization.Directive, error) { return nil, loadErr },
			})
			if got := r.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket"); got != want {
				t.Fatalf("prompt changed (memory=%v, error=%v): %q", withMemory, loadErr, got)
			}
		}
	}
}

func TestSystemPromptUsesSharedDirectiveOrderingAndScopeBeforeMemory(t *testing.T) {
	ctx := context.Background()
	linkID := memorytest.ID(21)
	all := []organization.Directive{
		{Kind: organization.DirectiveCommand, Content: "command"},
		{Kind: organization.DirectiveConvention, Content: "convention"},
		{Kind: organization.DirectiveRule, Content: "rule", Rel: organization.DirectiveRel{Projects: []string{memProject}}},
		{Kind: organization.DirectiveGuide, Content: "guide", Rel: organization.DirectiveRel{Repositories: []string{linkID}}},
		{Kind: organization.DirectiveWorkflow, Content: "workflow", Rel: organization.DirectiveRel{JobKinds: []string{"SESSION"}}},
		{Kind: organization.DirectiveRule, Content: "other project", Rel: organization.DirectiveRel{Projects: []string{memorytest.ID(11)}}},
		{Kind: organization.DirectiveRule, Content: "other repo", Rel: organization.DirectiveRel{Repositories: []string{memorytest.ID(22)}}},
		{Kind: organization.DirectiveRule, Content: "other job", Rel: organization.DirectiveRel{JobKinds: []string{"TICKETS_EXECUTION"}}},
		{Kind: organization.DirectiveRule, Content: "legacy", Name: organization.DefaultDirectiveNameExecFrame},
	}
	r := Runtime{
		Directives: sessionDirectiveLoader(&testutil.MockOrgDirectiveRepository{
			ListByOrganizationFn: func(context.Context) ([]organization.Directive, error) { return all, nil },
		}),
		Links: &testutil.MockVCSRepositoryLinkRepository{
			ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{{Link: vcs.RepositoryLink{ID: linkID}, Repository: vcs.Repository{ID: memRepo, FullName: "acme/api"}}}, nil
			},
		},
		UserMemory: usermemory.NewService(memorytest.NewUserNotes()),
	}
	got := r.SystemPrompt(ctx, memAccount, memOrg, memProject, "ticket")
	if !strings.HasPrefix(got, strings.TrimRight(BuildSystemPrompt([]string{`acme/api (branch main, workspace name usually "api")`}, ""), "\n")) {
		t.Fatal("built-in prefix changed")
	}
	want := "\nworkflow\n\nguide\n\nrule\n\nconvention\n\ncommand\n"
	if !strings.Contains(got, want) || strings.Index(got, want) > strings.Index(got, "naoki_remember_preference") {
		t.Fatalf("directive order or placement changed: %q", got)
	}
	for _, excluded := range []string{"other project", "other repo", "other job", "legacy"} {
		if strings.Contains(got, "\n"+excluded+"\n") {
			t.Fatalf("unexpected directive %q in prompt", excluded)
		}
	}
}
