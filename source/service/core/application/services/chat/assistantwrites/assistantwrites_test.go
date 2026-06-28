package assistantwrites_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/chat/assistantwrites"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	listdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	"naokiagents/service/core/application/usecases/testutil"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinsts "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	listinstrepos "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

// ── fakes for the narrow use-case interfaces ────────────────────────────────

type fakeTicketCreate struct{ last createticket.Command }

func (f *fakeTicketCreate) Execute(_ context.Context, c createticket.Command) (createticket.Response, error) {
	f.last = c
	return createticket.Response{ID: "tk-1", Name: c.Name, Status: "TO_DO"}, nil
}

type fakeTicketUpdate struct{}

func (fakeTicketUpdate) Execute(_ context.Context, c updateticket.Command) (updateticket.Response, error) {
	return updateticket.Response{ID: c.TicketID, Status: "TO_DO"}, nil
}

type fakeTicketDelete struct{ calls int }

func (f *fakeTicketDelete) Execute(_ context.Context, _ deleteticket.Command) (deleteticket.Response, error) {
	f.calls++
	return deleteticket.Response{}, nil
}

type fakeTicketMove struct{ last ticket.MoveCommand }

func (f *fakeTicketMove) Move(_ context.Context, _, ticketID string, m ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	f.last = m
	return &ticketmove.MoveResult{ID: ticketID, Name: "Demo", Status: string(m.Status)}, nil
}

type fakeProjectCreate struct{}

func (fakeProjectCreate) Execute(_ context.Context, c createproject.Command) (createproject.Response, error) {
	return createproject.Response{ID: "pj-1", Name: c.Name, TrackerAlias: c.Name}, nil
}

type fakeProjectUpdate struct{}

func (fakeProjectUpdate) Execute(_ context.Context, c updateproject.Command) (updateproject.Response, error) {
	return updateproject.Response{ID: c.ProjectID, Name: c.Name}, nil
}

type fakeProjectDelete struct{}

func (fakeProjectDelete) Execute(_ context.Context, _ deleteproject.Command) (deleteproject.Response, error) {
	return deleteproject.Response{}, nil
}

type fakeProjectList struct{}

func (fakeProjectList) Execute(_ context.Context, _ listprojects.Command) (listprojects.Response, error) {
	return listprojects.Response{Items: []listprojects.ProjectItem{{ID: "pj-1", Name: "Demo"}}}, nil
}

type fakeAgentCreate struct{}

func (fakeAgentCreate) Execute(_ context.Context, _ createagent.Command) (createagent.Response, error) {
	return createagent.Response{}, nil
}

type fakeAgentUpdate struct{}

func (fakeAgentUpdate) Execute(_ context.Context, _ updateagent.Command) (updateagent.Response, error) {
	return updateagent.Response{}, nil
}

type fakeAgentDelete struct{}

func (fakeAgentDelete) Execute(_ context.Context, _ deleteagent.Command) (deleteagent.Response, error) {
	return deleteagent.Response{}, nil
}

type fakeAgentList struct{}

func (fakeAgentList) Execute(_ context.Context, _ listagents.Command) (listagents.Response, error) {
	return listagents.Response{}, nil
}

type fakeLink struct{}

func (fakeLink) Execute(_ context.Context, _ linkskill.Command) (linkskill.Response, error) {
	return linkskill.Response{}, nil
}

type fakeUnlink struct{}

func (fakeUnlink) Execute(_ context.Context, _ unlinkskill.Command) (unlinkskill.Response, error) {
	return unlinkskill.Response{}, nil
}

type fakeDirCreate struct{}

func (fakeDirCreate) Execute(_ context.Context, _ createdirective.Command) (createdirective.Response, error) {
	return createdirective.Response{}, nil
}

type fakeDirUpdate struct{}

func (fakeDirUpdate) Execute(_ context.Context, _ updatedirective.Command) (updatedirective.Response, error) {
	return updatedirective.Response{}, nil
}

type fakeDirDelete struct{}

func (fakeDirDelete) Execute(_ context.Context, _ deletedirective.Command) (deletedirective.Response, error) {
	return deletedirective.Response{}, nil
}

type fakeDirList struct{}

func (fakeDirList) Execute(_ context.Context, _ listdirectives.Command) (listdirectives.Response, error) {
	return listdirectives.Response{}, nil
}

// ── GitHub connection fakes ─────────────────────────────────────────────────

type fakeGitHubOAuth struct{ last startoauth.Command }

func (f *fakeGitHubOAuth) Execute(_ context.Context, c startoauth.Command) (startoauth.Response, error) {
	f.last = c
	return startoauth.Response{RedirectURL: "https://github.com/login/oauth/authorize?state=abc"}, nil
}

type fakeGitHubInstallations struct {
	resp listinsts.Response
	err  error
}

func (f *fakeGitHubInstallations) Execute(_ context.Context, _ listinsts.Command) (listinsts.Response, error) {
	return f.resp, f.err
}

type fakeGitHubRepos struct {
	resp listinstrepos.Response
	err  error
}

func (f *fakeGitHubRepos) Execute(_ context.Context, _ listinstrepos.Command) (listinstrepos.Response, error) {
	return f.resp, f.err
}

type fakeGitHubLink struct {
	last createlink.Command
	err  error
}

func (f *fakeGitHubLink) Execute(_ context.Context, c createlink.Command) (createlink.Response, error) {
	f.last = c
	if f.err != nil {
		return createlink.Response{}, f.err
	}
	return createlink.Response{LinkID: "ln-1", ProjectID: c.ProjectID, RepoID: c.RepoID, RepoFullName: "octo/demo"}, nil
}

func newDeps() (assistantwrites.Deps, *fakeTicketCreate, *fakeTicketDelete) {
	tc := &fakeTicketCreate{}
	td := &fakeTicketDelete{}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{{ID: "tr-1", ProjectID: projectID}}, 1, nil
		},
	}
	return assistantwrites.Deps{
		CreateTicket:     tc,
		UpdateTicket:     fakeTicketUpdate{},
		DeleteTicket:     td,
		TicketMove:       &fakeTicketMove{},
		Trackers:         trackers,
		CreateProject:    fakeProjectCreate{},
		UpdateProject:    fakeProjectUpdate{},
		DeleteProject:    fakeProjectDelete{},
		ListProjects:     fakeProjectList{},
		Templates:        &testutil.MockTemplateRepository{},
		StartGitHubOAuth: &fakeGitHubOAuth{},
		ListGitHubInstallations: &fakeGitHubInstallations{resp: listinsts.Response{Installations: []listinsts.Installation{
			{ExternalID: "inst-1", AccountLogin: "octo", AccountType: "Organization"},
		}}},
		ListGitHubRepos: &fakeGitHubRepos{resp: listinstrepos.Response{Repositories: []listinstrepos.Repository{
			{RepoID: 42, FullName: "octo/demo", Private: true, Admin: true},
		}}},
		LinkGitHubRepo:  &fakeGitHubLink{},
		CreateAgent:     fakeAgentCreate{},
		UpdateAgent:     fakeAgentUpdate{},
		DeleteAgent:     fakeAgentDelete{},
		ListAgents:      fakeAgentList{},
		LinkSkill:       fakeLink{},
		UnlinkSkill:     fakeUnlink{},
		CreateDirective: fakeDirCreate{},
		UpdateDirective: fakeDirUpdate{},
		DeleteDirective: fakeDirDelete{},
		ListDirectives:  fakeDirList{},
		Log:             output.Discard,
	}, tc, td
}

func call(args map[string]any) output.LLMToolCall {
	raw, _ := json.Marshal(args)
	return output.LLMToolCall{Arguments: raw}
}

func TestTools_ExposesFullSet(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tools := svc.Tools("org-1", "acc-1")
	if len(tools) != 25 {
		t.Fatalf("tools = %d, want 25", len(tools))
	}
	want := []string{
		"naoki_ask_user",
		"naoki_create_ticket", "naoki_update_ticket", "naoki_transition_ticket", "naoki_delete_ticket",
		"naoki_create_project", "naoki_update_project", "naoki_delete_project", "naoki_list_projects",
		"naoki_search_templates", "naoki_create_project_from_template",
		"naoki_connect_github", "naoki_list_github_installations",
		"naoki_list_github_repositories", "naoki_create_project_from_repository",
		"naoki_create_agent", "naoki_update_agent", "naoki_delete_agent", "naoki_list_agents",
		"naoki_link_agent_skill", "naoki_unlink_agent_skill",
		"naoki_create_directive", "naoki_update_directive", "naoki_delete_directive", "naoki_list_directives",
	}
	got := map[string]bool{}
	for _, tl := range tools {
		got[tl.Schema().Name] = true
	}
	for _, n := range want {
		if !got[n] {
			t.Errorf("missing tool %q", n)
		}
	}
}

func TestTools_PanicsWithoutAccount(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on empty account id")
		}
	}()
	svc.Tools("org-1", "")
}

func find(t *testing.T, svc interfaces.AssistantWritesService, name string) agentloopsvc.Tool {
	t.Helper()
	for _, tl := range svc.Tools("org-1", "acc-1") {
		if tl.Schema().Name == name {
			return tl
		}
	}
	t.Fatalf("tool %q not found", name)
	return nil
}

func TestCreateTicket_ResolvesTrackerFromProject(t *testing.T) {
	deps, tc, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_create_ticket")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"project_id": "pj-1",
		"name":       "My ticket",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if tc.last.TrackerID != "tr-1" {
		t.Errorf("tracker = %q, want tr-1", tc.last.TrackerID)
	}
	if !strings.Contains(out.Content, "tk-1") {
		t.Errorf("output = %q, want ticket id", out.Content)
	}
}

func TestTransitionTicket_MovesStatus(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_transition_ticket")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"ticket_id": "tk-1",
		"status":    "IN_PROGRESS",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "IN_PROGRESS") {
		t.Errorf("output = %q, want new status", out.Content)
	}
}

func TestAskUser_EndsTurnCleanly(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_ask_user")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"question": "Delete ticket tk-1?",
		"kind":     "confirm",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Fatalf("ask_user should abort with DONE; got abort=%v stop=%q", out.Abort, out.StopReason)
	}
	if !strings.Contains(out.Content, "Delete ticket tk-1?") {
		t.Errorf("content = %q, want the question", out.Content)
	}
}

func TestDeleteTicket_RequiresConfirmation(t *testing.T) {
	deps, _, td := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_delete_ticket")

	// Without confirm: no deletion, guidance returned.
	out, err := tool.Execute(context.Background(), call(map[string]any{"ticket_id": "tk-9"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if td.calls != 0 {
		t.Fatalf("delete called %d times before confirm, want 0", td.calls)
	}
	if !strings.Contains(strings.ToLower(out.Content), "confirm") {
		t.Errorf("expected confirmation prompt, got %q", out.Content)
	}

	// With confirm: deletion happens.
	if _, err := tool.Execute(context.Background(), call(map[string]any{"ticket_id": "tk-9", "confirm": true})); err != nil {
		t.Fatalf("execute confirm: %v", err)
	}
	if td.calls != 1 {
		t.Fatalf("delete called %d times after confirm, want 1", td.calls)
	}
}

func TestConnectGitHub_EndsTurnWithURL(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_connect_github")
	out, err := tool.Execute(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Fatalf("connect should abort with DONE; got abort=%v stop=%q", out.Abort, out.StopReason)
	}
	if !strings.Contains(out.Content, "github_connect") || !strings.Contains(out.Content, "github.com/login/oauth/authorize") {
		t.Errorf("content = %q, want connect card with authorize url", out.Content)
	}
}

func TestListGitHubInstallations_ListsAccounts(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_github_installations")
	out, err := tool.Execute(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "inst-1") || !strings.Contains(out.Content, "octo") {
		t.Errorf("content = %q, want installation id and account", out.Content)
	}
}

func TestListGitHubInstallations_NoIdentityGuidesConnect(t *testing.T) {
	deps, _, _ := newDeps()
	deps.ListGitHubInstallations = &fakeGitHubInstallations{err: listinsts.ErrNoIdentity}
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_github_installations")
	out, err := tool.Execute(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "naoki_connect_github") {
		t.Errorf("content = %q, want a pointer to naoki_connect_github", out.Content)
	}
}

func TestListGitHubRepositories_EndsTurnWithRepos(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_github_repositories")
	out, err := tool.Execute(context.Background(), call(map[string]any{"installation_id": "inst-1"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Fatalf("repo list should abort with DONE; got abort=%v stop=%q", out.Abort, out.StopReason)
	}
	if !strings.Contains(out.Content, "github_repos") || !strings.Contains(out.Content, "octo/demo") || !strings.Contains(out.Content, "42") {
		t.Errorf("content = %q, want repos card with repo full name and id", out.Content)
	}
}

func TestListGitHubRepositories_RequiresInstallationID(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_github_repositories")
	out, err := tool.Execute(context.Background(), call(map[string]any{}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if out.Abort {
		t.Errorf("missing installation_id should not end the turn")
	}
	if !strings.Contains(out.Content, "installation_id") {
		t.Errorf("content = %q, want missing installation_id guidance", out.Content)
	}
}

func TestCreateProjectFromRepository_CreatesAndLinks(t *testing.T) {
	deps, _, _ := newDeps()
	link := &fakeGitHubLink{}
	deps.LinkGitHubRepo = link
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_create_project_from_repository")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":            "Demo",
		"installation_id": "inst-1",
		"repo_id":         42,
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if link.last.ProjectID != "pj-1" || link.last.RepoID != 42 || link.last.ExternalInstallationID != "inst-1" {
		t.Errorf("link command = %+v, want project pj-1, repo 42, installation inst-1", link.last)
	}
	if !strings.Contains(out.Content, "project_preview") || !strings.Contains(out.Content, "pj-1") {
		t.Errorf("content = %q, want project preview card with id", out.Content)
	}
}

func TestCreateProjectFromRepository_LinkFailureReported(t *testing.T) {
	deps, _, _ := newDeps()
	deps.LinkGitHubRepo = &fakeGitHubLink{err: createlink.ErrAlreadyLinked}
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_create_project_from_repository")
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":            "Demo",
		"installation_id": "inst-1",
		"repo_id":         42,
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "could not connect") {
		t.Errorf("content = %q, want a link-failure explanation", out.Content)
	}
}

func TestGitHubTools_NotConfigured(t *testing.T) {
	deps, _, _ := newDeps()
	deps.StartGitHubOAuth = nil
	deps.ListGitHubInstallations = nil
	deps.ListGitHubRepos = nil
	deps.LinkGitHubRepo = nil
	svc := assistantwrites.NewService(deps)

	cases := map[string]map[string]any{
		"naoki_connect_github":                 nil,
		"naoki_list_github_installations":      nil,
		"naoki_list_github_repositories":       {"installation_id": "inst-1"},
		"naoki_create_project_from_repository": {"name": "Demo", "installation_id": "inst-1", "repo_id": 42},
	}
	for name, args := range cases {
		out, err := find(t, svc, name).Execute(context.Background(), call(args))
		if err != nil {
			t.Fatalf("%s execute: %v", name, err)
		}
		if !strings.Contains(strings.ToLower(out.Content), "not configured") {
			t.Errorf("%s content = %q, want a not-configured message", name, out.Content)
		}
	}
}
