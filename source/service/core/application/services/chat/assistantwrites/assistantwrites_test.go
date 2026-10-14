package assistantwrites_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/chat/assistantwrites"
	"naokiagents/service/core/application/services/currentorganization"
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
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	mcpoauthstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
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
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// ── fakes for the narrow use-case interfaces ────────────────────────────────

type fakeTicketCreate struct {
	last createticket.Command
	resp createticket.Response
}

func (f *fakeTicketCreate) Execute(_ context.Context, c createticket.Command) (createticket.Response, error) {
	f.last = c
	if f.resp.ID != "" {
		return f.resp, nil
	}
	return createticket.Response{ID: "tk-1", Name: c.Name, Status: "TO_DO"}, nil
}

type fakeSessionCreate struct {
	last assistantwrites.StartSessionCommand
	resp assistantwrites.StartSessionResponse
}

func (f *fakeSessionCreate) Execute(_ context.Context, c assistantwrites.StartSessionCommand) (assistantwrites.StartSessionResponse, error) {
	f.last = c
	if f.resp.ID == "" {
		return assistantwrites.StartSessionResponse{ID: "0190a000-0000-7000-8000-000000000002", Name: c.Name}, nil
	}
	return f.resp, nil
}

type fakeSpawnAppender struct {
	last conversations.AppendSpawned
	err  error
}

type captureLogger struct{ entries []domainlog.Entry }

func (l *captureLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return l }
func (l *captureLogger) Log(entry domainlog.Writable) {
	l.entries = append(l.entries, domainlog.Snapshot(entry))
}

func (f *fakeSpawnAppender) AppendSpawned(_ context.Context, c conversations.AppendSpawned) (conversations.Message, error) {
	f.last = c
	return conversations.Message{}, f.err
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

func (f *fakeTicketMove) Move(_ context.Context, ticketID string, m ticket.MoveCommand) (*ticketmove.MoveResult, error) {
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

// ── Skill fakes ─────────────────────────────────────────────────────────────

type fakeSkillCreate struct{ last createskill.Command }

func (f *fakeSkillCreate) Execute(_ context.Context, c createskill.Command) (createskill.Response, error) {
	f.last = c
	return createskill.Response{Skill: organization.Skill{ID: "sk-1", Name: c.Name, Description: c.Description, Content: c.Content}}, nil
}

type fakeSkillUpdate struct{ last updateskill.Command }

func (f *fakeSkillUpdate) Execute(_ context.Context, c updateskill.Command) (updateskill.Response, error) {
	f.last = c
	name := "Updated skill"
	if c.Name != nil {
		name = *c.Name
	}
	return updateskill.Response{Skill: organization.Skill{ID: c.SkillID, Name: name}}, nil
}

type fakeSkillDelete struct{ last deleteskill.Command }

func (f *fakeSkillDelete) Execute(_ context.Context, c deleteskill.Command) (deleteskill.Response, error) {
	f.last = c
	return deleteskill.Response{}, nil
}

type fakeSkillList struct{ resp listskills.Response }

func (f *fakeSkillList) Execute(_ context.Context, _ listskills.Command) (listskills.Response, error) {
	return f.resp, nil
}

// ── MCP server fakes ────────────────────────────────────────────────────────

type fakeMCPUpsert struct{ last mcpupsert.Command }

func (f *fakeMCPUpsert) Execute(_ context.Context, c mcpupsert.Command) (mcpupsert.Response, error) {
	f.last = c
	return mcpupsert.Response{Name: c.Name, URL: c.URL, Enabled: c.Enabled, IsOrgScoped: c.IsOrgScoped, IsAllProjects: c.IsAllProjects}, nil
}

type fakeMCPDelete struct{ last mcpdelete.Command }

func (f *fakeMCPDelete) Execute(_ context.Context, c mcpdelete.Command) (mcpdelete.Response, error) {
	f.last = c
	return mcpdelete.Response{}, nil
}

type fakeMCPList struct{ resp mcplist.Response }

func (f *fakeMCPList) Execute(_ context.Context, _ mcplist.Command) (mcplist.Response, error) {
	return f.resp, nil
}

type fakeMCPLink struct{ last mcplink.Command }

func (f *fakeMCPLink) Execute(_ context.Context, c mcplink.Command) (mcplink.Response, error) {
	f.last = c
	return mcplink.Response{}, nil
}

type fakeMCPUnlink struct{ last mcpunlink.Command }

func (f *fakeMCPUnlink) Execute(_ context.Context, c mcpunlink.Command) (mcpunlink.Response, error) {
	f.last = c
	return mcpunlink.Response{}, nil
}

type fakeMCPOAuthStart struct{ last mcpoauthstart.Command }

func (f *fakeMCPOAuthStart) Execute(_ context.Context, c mcpoauthstart.Command) (mcpoauthstart.Response, error) {
	f.last = c
	return mcpoauthstart.Response{RedirectURL: "https://auth.example.com/authorize?x=1", AuthorizationServer: "auth.example.com"}, nil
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
		CreateSession:    &fakeSessionCreate{},
		UpdateTicket:     fakeTicketUpdate{},
		DeleteTicket:     td,
		TicketMove:       &fakeTicketMove{},
		Trackers:         trackers,
		Permissions:      &testutil.MockPermissionEnforcer{},
		Conversations:    &fakeSpawnAppender{},
		OrganizationID:   "0190a000-0000-7000-8000-000000000010",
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
		CreateSkill:     &fakeSkillCreate{},
		UpdateSkill:     &fakeSkillUpdate{},
		DeleteSkill:     &fakeSkillDelete{},
		ListSkills:      &fakeSkillList{},
		UpsertMCPServer: &fakeMCPUpsert{},
		DeleteMCPServer: &fakeMCPDelete{},
		ListMCPServers:  &fakeMCPList{},
		LinkMCPServer:   &fakeMCPLink{},
		UnlinkMCPServer: &fakeMCPUnlink{},
		StartMCPOAuth:   &fakeMCPOAuthStart{},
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
	tools := svc.Tools("acc-1", "")
	want := []string{
		"naoki_ask_user",
		"naoki_suggest_actions",
		"naoki_create_ticket", "naoki_start_session", "naoki_update_ticket", "naoki_transition_ticket", "naoki_delete_ticket",
		"naoki_create_project", "naoki_update_project", "naoki_delete_project", "naoki_list_projects",
		"naoki_search_templates",
		"naoki_connect_github", "naoki_list_github_installations",
		"naoki_list_github_repositories", "naoki_create_project_from_repository",
		"naoki_list_project_repos", "naoki_link_repo_to_project", "naoki_add_template_repo_to_project",
		"naoki_create_agent", "naoki_update_agent", "naoki_delete_agent", "naoki_list_agents",
		"naoki_link_agent_skill", "naoki_unlink_agent_skill",
		"naoki_create_directive", "naoki_update_directive", "naoki_delete_directive", "naoki_list_directives",
		"naoki_create_skill", "naoki_update_skill", "naoki_delete_skill", "naoki_list_skills",
		"naoki_list_mcp_servers", "naoki_configure_mcp_server", "naoki_delete_mcp_server",
		"naoki_link_mcp_server", "naoki_unlink_mcp_server", "naoki_connect_mcp_server",
		"naoki_show_design_canvas", "naoki_show_backend_canvas", "naoki_show_web_research",
	}
	if len(tools) != len(want) {
		t.Fatalf("tools = %d, want %d", len(tools), len(want))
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

func TestHelpTools_ExposesExactSet(t *testing.T) {
	deps, _, _ := newDeps()
	svc := assistantwrites.NewService(deps)
	want := []string{
		"naoki_ask_user", "naoki_suggest_actions", "naoki_create_ticket", "naoki_start_session", "naoki_list_projects",
		"naoki_connect_github", "naoki_list_github_installations", "naoki_list_github_repositories",
		"naoki_create_project_from_repository", "naoki_list_project_repos", "naoki_link_repo_to_project",
		"naoki_list_mcp_servers", "naoki_configure_mcp_server", "naoki_delete_mcp_server",
		"naoki_link_mcp_server", "naoki_unlink_mcp_server", "naoki_connect_mcp_server",
	}
	got := map[string]bool{}
	for _, tool := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000011") {
		got[tool.Schema().Name] = true
	}
	if len(got) != len(want) {
		t.Fatalf("help tools = %d, want %d (%v)", len(got), len(want), got)
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("missing help tool %q", name)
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
	svc.Tools("", "")
}

func find(t *testing.T, svc interfaces.AssistantWritesService, name string) agentloopsvc.Tool {
	t.Helper()
	for _, tl := range svc.Tools("acc-1", "") {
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

func TestCreateTicket_AssistantRecordsSpawnButSessionScopeDoesNot(t *testing.T) {
	deps, tc, _ := newDeps()
	tc.resp = createticket.Response{ID: "0190a000-0000-7000-8000-000000000021", Name: "My ticket", Status: "TO_DO"}
	spawns := &fakeSpawnAppender{}
	deps.Conversations = spawns
	svc := assistantwrites.NewService(deps)

	var assistantTool agentloopsvc.Tool
	for _, tool := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000022") {
		if tool.Schema().Name == "naoki_create_ticket" {
			assistantTool = tool
		}
	}
	if assistantTool == nil {
		t.Fatal("assistant create ticket tool not found")
	}
	if _, err := assistantTool.Execute(context.Background(), call(map[string]any{"project_id": "pj-1", "name": "My ticket"})); err != nil {
		t.Fatal(err)
	}
	if spawns.last.ThreadID != "0190a000-0000-7000-8000-000000000022" || spawns.last.TicketID != tc.resp.ID || spawns.last.TicketKind != "ticket" {
		t.Fatalf("spawn = %#v", spawns.last)
	}

	spawns.last = conversations.AppendSpawned{}
	for _, tool := range svc.SessionTools("acc-1", interfaces.SessionToolScope{TicketID: "own", ProjectID: "pj-1"}) {
		if tool.Schema().Name == "naoki_create_ticket" {
			if _, err := tool.Execute(context.Background(), call(map[string]any{"name": "Follow-up"})); err != nil {
				t.Fatal(err)
			}
		}
	}
	if spawns.last != (conversations.AppendSpawned{}) {
		t.Fatalf("session-scoped create wrote spawn = %#v", spawns.last)
	}
}

func TestCreateTicket_SpawnFailureDoesNotFailCreatedTicket(t *testing.T) {
	deps, tc, _ := newDeps()
	tc.resp = createticket.Response{ID: "0190a000-0000-7000-8000-000000000025", Name: "My ticket", Status: "TO_DO"}
	deps.Conversations = &fakeSpawnAppender{err: errors.New("event unavailable")}
	logger := &captureLogger{}
	deps.Log = logger
	svc := assistantwrites.NewService(deps)
	var tool agentloopsvc.Tool
	for _, candidate := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000026") {
		if candidate.Schema().Name == "naoki_create_ticket" {
			tool = candidate
		}
	}
	out, err := tool.Execute(context.Background(), call(map[string]any{"project_id": "pj-1", "name": "My ticket"}))
	if err != nil || !strings.Contains(out.Content, tc.resp.ID) {
		t.Fatalf("output = %q, err = %v", out.Content, err)
	}
	if len(logger.entries) != 1 || logger.entries[0].Level() != domainlog.LevelWarn {
		t.Fatalf("logs = %#v", logger.entries)
	}
}

func TestStartSession_SuccessReturnsPrefilledCardAndSpawn(t *testing.T) {
	deps, _, _ := newDeps()
	creator := &fakeSessionCreate{}
	spawns := &fakeSpawnAppender{}
	deps.CreateSession = creator
	deps.Conversations = spawns
	svc := assistantwrites.NewService(deps)
	var tool agentloopsvc.Tool
	for _, candidate := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000031") {
		if candidate.Schema().Name == "naoki_start_session" {
			tool = candidate
		}
	}
	if tool == nil {
		t.Fatal("start session tool not found")
	}
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"project_id": "0190a000-0000-7000-8000-000000000032",
		"name":       "Fix checkout",
		"prompt":     "Implement the checkout request",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if creator.last.Description != "Implement the checkout request" || creator.last.AccountID != "acc-1" {
		t.Fatalf("create command = %#v", creator.last)
	}
	var card struct {
		Card    string `json:"card"`
		Message string `json:"message"`
		Actions []struct {
			Kind   string `json:"kind"`
			Draft  string `json:"draft"`
			Target struct {
				Kind     string `json:"kind"`
				TicketID string `json:"ticketId"`
			} `json:"target"`
		} `json:"actions"`
	}
	if err := json.Unmarshal([]byte(out.Content), &card); err != nil {
		t.Fatal(err)
	}
	if card.Card != "action_buttons" || len(card.Actions) != 1 || card.Actions[0].Kind != "navigate" || card.Actions[0].Target.Kind != "session" || card.Actions[0].Target.TicketID == "" || card.Actions[0].Draft != "Implement the checkout request" {
		t.Fatalf("card = %#v", card)
	}
	if !strings.Contains(card.Message, `Created session`) || spawns.last.TicketKind != "session" || spawns.last.ThreadID == "" {
		t.Fatalf("message = %q, spawn = %#v", card.Message, spawns.last)
	}
}

func TestStartSession_RejectsMissingParamsAndPermission(t *testing.T) {
	for _, missing := range []string{"project_id", "name", "prompt"} {
		t.Run("missing "+missing, func(t *testing.T) {
			deps, _, _ := newDeps()
			svc := assistantwrites.NewService(deps)
			args := map[string]any{"project_id": "p", "name": "n", "prompt": "do it"}
			delete(args, missing)
			var tool agentloopsvc.Tool
			for _, candidate := range svc.HelpTools("acc-1", "thread") {
				if candidate.Schema().Name == "naoki_start_session" {
					tool = candidate
				}
			}
			out, err := tool.Execute(context.Background(), call(args))
			if err != nil || !strings.Contains(out.Content, "missing required `"+missing+"`") {
				t.Fatalf("output = %q, err = %v", out.Content, err)
			}
		})
	}

	deps, _, _ := newDeps()
	creator := &fakeSessionCreate{}
	deps.CreateSession = creator
	deps.Permissions = &testutil.MockPermissionEnforcer{CanInProjectFn: func(context.Context, string, string, string, string) error {
		return output.ErrForbidden
	}}
	svc := assistantwrites.NewService(deps)
	var tool agentloopsvc.Tool
	for _, candidate := range svc.HelpTools("acc-1", "thread") {
		if candidate.Schema().Name == "naoki_start_session" {
			tool = candidate
		}
	}
	out, err := tool.Execute(context.Background(), call(map[string]any{"project_id": "p", "name": "n", "prompt": "do it"}))
	if err != nil || !strings.Contains(out.Content, "not allowed") || creator.last.ProjectID != "" {
		t.Fatalf("output = %q, command = %#v, err = %v", out.Content, creator.last, err)
	}
}

func TestStartSession_EventFailureLeavesCreationSuccessful(t *testing.T) {
	deps, _, _ := newDeps()
	spawns := &fakeSpawnAppender{err: errors.New("event unavailable")}
	logger := &captureLogger{}
	deps.Conversations = spawns
	deps.Log = logger
	svc := assistantwrites.NewService(deps)
	var tool agentloopsvc.Tool
	for _, candidate := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000041") {
		if candidate.Schema().Name == "naoki_start_session" {
			tool = candidate
		}
	}
	out, err := tool.Execute(context.Background(), call(map[string]any{"project_id": "p", "name": "n", "prompt": "do it"}))
	if err != nil || !strings.Contains(out.Content, "Created session") {
		t.Fatalf("output = %q, err = %v", out.Content, err)
	}
	if len(logger.entries) != 1 || logger.entries[0].Level() != domainlog.LevelWarn {
		t.Fatalf("logs = %#v", logger.entries)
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
	if !out.Abort || out.StopReason != agentloopsvc.StopAwaitingUser {
		t.Fatalf("ask_user should abort with AWAITING_USER; got abort=%v stop=%q", out.Abort, out.StopReason)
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

func TestCreateSkill_CreatesReusableSkill(t *testing.T) {
	deps, _, _ := newDeps()
	create := &fakeSkillCreate{}
	deps.CreateSkill = create
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_create_skill")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":        "Frontend review",
		"description": "Review UI work",
		"content":     "Check accessibility, layout, and state handling.",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if create.last.Name != "Frontend review" || create.last.Content == "" {
		t.Fatalf("create cmd = %+v, want name/content set", create.last)
	}
	if !strings.Contains(out.Content, "sk-1") || !strings.Contains(out.Content, "Frontend review") {
		t.Errorf("content = %q, want created skill id and name", out.Content)
	}
}

func TestListSkills_RendersDescriptions(t *testing.T) {
	deps, _, _ := newDeps()
	deps.ListSkills = &fakeSkillList{resp: listskills.Response{Skills: []organization.Skill{{
		ID:          "sk-1",
		Name:        "Frontend review",
		Description: "Review UI work",
	}}}}
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_skills")

	out, err := tool.Execute(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "sk-1") || !strings.Contains(out.Content, "Review UI work") {
		t.Errorf("content = %q, want skill id and description", out.Content)
	}
}

func TestDeleteSkill_RequiresConfirmation(t *testing.T) {
	deps, _, _ := newDeps()
	del := &fakeSkillDelete{}
	deps.DeleteSkill = del
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_delete_skill")

	out, err := tool.Execute(context.Background(), call(map[string]any{"skill_id": "sk-1"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if del.last.SkillID != "" {
		t.Fatalf("delete ran before confirm: %+v", del.last)
	}
	if !strings.Contains(strings.ToLower(out.Content), "confirm") {
		t.Errorf("content = %q, want confirmation prompt", out.Content)
	}

	if _, err := tool.Execute(context.Background(), call(map[string]any{"skill_id": "sk-1", "confirm": true})); err != nil {
		t.Fatalf("execute confirm: %v", err)
	}
	if del.last.SkillID != "sk-1" {
		t.Fatalf("delete cmd = %+v, want skill sk-1", del.last)
	}
}

func TestConfigureMCPServer_UpsertsWithScope(t *testing.T) {
	deps, _, _ := newDeps()
	up := &fakeMCPUpsert{}
	deps.UpsertMCPServer = up
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_configure_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":            "company-wiki",
		"url":             "https://wiki.example.com/mcp",
		"is_all_projects": true,
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if up.last.Name != "company-wiki" || up.last.URL != "https://wiki.example.com/mcp" {
		t.Fatalf("upsert cmd = %+v, want name/url set", up.last)
	}
	if !up.last.Enabled {
		t.Errorf("enabled default = false, want true")
	}
	if !up.last.IsAllProjects || !up.last.IsOrgScoped {
		t.Errorf("scope = all_projects:%v org:%v, want both true", up.last.IsAllProjects, up.last.IsOrgScoped)
	}
	if !strings.Contains(out.Content, "company-wiki") {
		t.Errorf("content = %q, want the saved name", out.Content)
	}
}

func TestConfigureMCPServer_DefaultsToAssistantAndAllProjects(t *testing.T) {
	deps, _, _ := newDeps()
	up := &fakeMCPUpsert{}
	deps.UpsertMCPServer = up
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_configure_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name": "notion-vcs",
		"url":  "https://notion.example.com/mcp",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !up.last.Enabled || !up.last.IsOrgScoped || !up.last.IsAllProjects {
		t.Fatalf("defaults = enabled:%v org:%v all_projects:%v, want all true", up.last.Enabled, up.last.IsOrgScoped, up.last.IsAllProjects)
	}
	if !strings.Contains(out.Content, "rosvelt_assistant=true") || !strings.Contains(out.Content, "all_projects=true") {
		t.Fatalf("content = %q, want visible scope confirmation", out.Content)
	}
}

func TestConfigureMCPServer_CanRestrictToLinkedProjects(t *testing.T) {
	deps, _, _ := newDeps()
	up := &fakeMCPUpsert{}
	deps.UpsertMCPServer = up
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_configure_mcp_server")

	_, err := tool.Execute(context.Background(), call(map[string]any{
		"name":            "private-source",
		"url":             "https://private.example.com/mcp",
		"is_org_scoped":   false,
		"is_all_projects": false,
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if up.last.IsOrgScoped || up.last.IsAllProjects {
		t.Fatalf("scope = org:%v all_projects:%v, want both false when explicitly restricted", up.last.IsOrgScoped, up.last.IsAllProjects)
	}
}

func TestConfigureMCPServer_RequiresNameAndURL(t *testing.T) {
	deps, _, _ := newDeps()
	up := &fakeMCPUpsert{}
	deps.UpsertMCPServer = up
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_configure_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{"name": "x"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if up.last.Name != "" {
		t.Fatalf("upsert should not run without url; got %+v", up.last)
	}
	if !strings.Contains(out.Content, "required") {
		t.Errorf("content = %q, want a required-args message", out.Content)
	}
}

func TestDeleteMCPServer_RequiresConfirmation(t *testing.T) {
	deps, _, _ := newDeps()
	del := &fakeMCPDelete{}
	deps.DeleteMCPServer = del
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_delete_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{"name": "company-wiki"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if del.last.Name != "" {
		t.Fatalf("delete ran before confirm: %+v", del.last)
	}
	if !strings.Contains(strings.ToLower(out.Content), "confirm") {
		t.Errorf("content = %q, want confirmation prompt", out.Content)
	}

	if _, err := tool.Execute(context.Background(), call(map[string]any{"name": "company-wiki", "confirm": true})); err != nil {
		t.Fatalf("execute confirm: %v", err)
	}
	if del.last.Name != "company-wiki" {
		t.Fatalf("delete cmd = %+v, want name company-wiki", del.last)
	}
}

func TestLinkMCPServer_LinksToProject(t *testing.T) {
	deps, _, _ := newDeps()
	link := &fakeMCPLink{}
	deps.LinkMCPServer = link
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_link_mcp_server")

	if _, err := tool.Execute(context.Background(), call(map[string]any{"name": "company-wiki", "project_id": "pr-1"})); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if link.last.Name != "company-wiki" || link.last.ProjectID != "pr-1" {
		t.Fatalf("link cmd = %+v, want name/project set", link.last)
	}
}

func TestConnectMCPServer_EndsTurnWithCard(t *testing.T) {
	deps, _, _ := newDeps()
	start := &fakeMCPOAuthStart{}
	deps.StartMCPOAuth = start
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_connect_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{"name": "company-wiki"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if start.last.Name != "company-wiki" {
		t.Fatalf("start cmd = %+v, want name company-wiki", start.last)
	}
	if !out.Abort || out.StopReason != agentloopsvc.StopDone {
		t.Fatalf("connect should abort with DONE; got abort=%v stop=%q", out.Abort, out.StopReason)
	}
	if !strings.Contains(out.Content, "mcp_connect") || !strings.Contains(out.Content, "auth.example.com") {
		t.Errorf("content = %q, want mcp_connect card with authorize url", out.Content)
	}
}

func TestConnectMCPServer_NotConfigured(t *testing.T) {
	deps, _, _ := newDeps()
	deps.StartMCPOAuth = nil
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_connect_mcp_server")

	out, err := tool.Execute(context.Background(), call(map[string]any{"name": "company-wiki"}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(strings.ToLower(out.Content), "not configured") {
		t.Errorf("content = %q, want a not-configured message", out.Content)
	}
}

func TestListMCPServers_RendersScope(t *testing.T) {
	deps, _, _ := newDeps()
	deps.ListMCPServers = &fakeMCPList{resp: mcplist.Response{Servers: []mcplist.ServerItem{{
		Name:          "company-wiki",
		URL:           "https://wiki.example.com/mcp",
		Enabled:       true,
		IsAllProjects: true,
		Status:        "connected",
	}}}}
	svc := assistantwrites.NewService(deps)
	tool := find(t, svc, "naoki_list_mcp_servers")

	out, err := tool.Execute(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.Content, "company-wiki") || !strings.Contains(out.Content, "all projects") {
		t.Errorf("content = %q, want name and scope", out.Content)
	}
}

// ── session tools: project-scoped authoring ─────────────────────────────────

// sessionDeps wires the ticket→tracker→project chain a scoped session walks to
// decide whether a ticket id is inside its project. tk-own and tk-sibling live
// in pj-1 (the session's project); tk-foreign lives in pj-2.
func sessionDeps() (assistantwrites.Deps, *recordingTicketUpdate) {
	deps, _, _ := newDeps()
	upd := &recordingTicketUpdate{}
	deps.UpdateTicket = upd
	deps.Tickets = &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			switch id {
			case "tk-sibling":
				return &ticket.Ticket{ID: id, TicketTrackerID: "tr-1"}, nil
			case "tk-foreign":
				return &ticket.Ticket{ID: id, TicketTrackerID: "tr-2"}, nil
			default:
				return nil, nil
			}
		},
	}
	deps.Trackers = &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			switch id {
			case "tr-1":
				return &tickettracker.TicketTracker{ID: id, ProjectID: "pj-1"}, nil
			case "tr-2":
				return &tickettracker.TicketTracker{ID: id, ProjectID: "pj-2"}, nil
			default:
				return nil, nil
			}
		},
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{{ID: "tr-1", ProjectID: projectID}}, 1, nil
		},
	}
	return deps, upd
}

type recordingTicketUpdate struct{ last updateticket.Command }

func (f *recordingTicketUpdate) Execute(_ context.Context, c updateticket.Command) (updateticket.Response, error) {
	f.last = c
	return updateticket.Response{ID: c.TicketID, Status: "IN_PROGRESS"}, nil
}

func sessionScope() interfaces.SessionToolScope {
	return interfaces.SessionToolScope{TicketID: "tk-own", ProjectID: "pj-1"}
}

func findSession(t *testing.T, svc interfaces.AssistantWritesService, name string) agentloopsvc.Tool {
	t.Helper()
	for _, tl := range svc.SessionTools("acc-1", sessionScope()) {
		if tl.Schema().Name == name {
			return tl
		}
	}
	t.Fatalf("session tool %q not found", name)
	return nil
}

func TestSessionTools_ExposesProjectScopedSurface(t *testing.T) {
	deps, _ := sessionDeps()
	svc := assistantwrites.NewService(deps)
	want := []string{
		"naoki_ask_user",
		"naoki_create_ticket", "naoki_update_ticket",
	}
	tools := svc.SessionTools("acc-1", sessionScope())
	if len(tools) != len(want) {
		t.Fatalf("session tools = %d, want %d", len(tools), len(want))
	}
	got := map[string]bool{}
	for _, tl := range tools {
		got[tl.Schema().Name] = true
	}
	for _, n := range want {
		if !got[n] {
			t.Errorf("missing session tool %q", n)
		}
	}
	// The org-wide surface — projects, agents, skills, deletes, MCP catalog — stays with chat.
	for _, n := range []string{
		"naoki_delete_ticket", "naoki_transition_ticket", "naoki_create_project",
		"naoki_create_agent", "naoki_create_skill", "naoki_delete_agent", "naoki_delete_skill",
		"naoki_list_mcp_servers",
	} {
		if got[n] {
			t.Errorf("session must not expose %q", n)
		}
	}
}

func TestSessionUpdateTicket_DefaultsToOwnTicket(t *testing.T) {
	deps, upd := sessionDeps()
	svc := assistantwrites.NewService(deps)
	tool := findSession(t, svc, "naoki_update_ticket")

	if _, err := tool.Execute(context.Background(), call(map[string]any{
		"description": "clarified scope",
	})); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if upd.last.TicketID != "tk-own" {
		t.Errorf("ticket = %q, want the session's own ticket tk-own", upd.last.TicketID)
	}
	// The model is only told ticket_id is optional through the schema, so the
	// default above is unreachable if the schema still requires it.
	if strings.Contains(string(tool.Schema().Schema), `"required"`) {
		t.Errorf("schema = %s, want ticket_id optional for a session", tool.Schema().Schema)
	}
}

func TestSessionUpdateTicket_AllowsSameProjectRefusesOthers(t *testing.T) {
	deps, upd := sessionDeps()
	svc := assistantwrites.NewService(deps)
	tool := findSession(t, svc, "naoki_update_ticket")

	if _, err := tool.Execute(context.Background(), call(map[string]any{
		"ticket_id": "tk-sibling",
		"priority":  2,
	})); err != nil {
		t.Fatalf("execute sibling: %v", err)
	}
	if upd.last.TicketID != "tk-sibling" {
		t.Errorf("ticket = %q, want tk-sibling", upd.last.TicketID)
	}

	upd.last = updateticket.Command{}
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"ticket_id": "tk-foreign",
		"priority":  2,
	}))
	if err != nil {
		t.Fatalf("execute foreign: %v", err)
	}
	if upd.last.TicketID != "" {
		t.Fatalf("foreign ticket %q was updated, want refusal", upd.last.TicketID)
	}
	if !strings.Contains(out.Content, "outside this session's project") {
		t.Errorf("content = %q, want an out-of-scope refusal", out.Content)
	}
}

func TestSessionCreateTicket_FilesIntoOwnProject(t *testing.T) {
	deps, _ := sessionDeps()
	tc := &fakeTicketCreate{}
	deps.CreateTicket = tc
	svc := assistantwrites.NewService(deps)
	tool := findSession(t, svc, "naoki_create_ticket")

	if _, err := tool.Execute(context.Background(), call(map[string]any{
		"name": "Follow-up: migrate config",
	})); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if tc.last.TrackerID != "tr-1" {
		t.Errorf("tracker = %q, want the session project's default tracker tr-1", tc.last.TrackerID)
	}

	tc.last = createticket.Command{}
	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":       "Sneaky",
		"project_id": "pj-2",
	}))
	if err != nil {
		t.Fatalf("execute foreign project: %v", err)
	}
	if tc.last.TrackerID != "" {
		t.Fatalf("ticket filed into %q, want refusal", tc.last.TrackerID)
	}
	if !strings.Contains(out.Content, "own project") {
		t.Errorf("content = %q, want an out-of-scope refusal", out.Content)
	}
}

func TestSessionCreateTicket_RefusesForeignTracker(t *testing.T) {
	deps, _ := sessionDeps()
	tc := &fakeTicketCreate{}
	deps.CreateTicket = tc
	svc := assistantwrites.NewService(deps)
	tool := findSession(t, svc, "naoki_create_ticket")

	out, err := tool.Execute(context.Background(), call(map[string]any{
		"name":       "Sneaky",
		"tracker_id": "tr-2",
	}))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if tc.last.TrackerID != "" {
		t.Fatalf("ticket filed into %q, want refusal", tc.last.TrackerID)
	}
	if !strings.Contains(out.Content, "not in this session's project") {
		t.Errorf("content = %q, want a tracker refusal", out.Content)
	}
}

func TestSessionTools_PanicsWithoutAccount(t *testing.T) {
	deps, _ := sessionDeps()
	svc := assistantwrites.NewService(deps)
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on empty account id")
		}
	}()
	svc.SessionTools("", sessionScope())
}

// The boot smoke resolves the service without an organization, so the
// constructor must accept an empty one and take it from the request instead.
func TestCreateTicket_SpawnUsesRequestOrganizationWhenDepsHaveNone(t *testing.T) {
	deps, tc, _ := newDeps()
	tc.resp = createticket.Response{ID: "0190a000-0000-7000-8000-000000000021", Name: "My ticket", Status: "TO_DO"}
	spawns := &fakeSpawnAppender{}
	deps.Conversations = spawns
	deps.OrganizationID = ""
	svc := assistantwrites.NewService(deps)

	ctx := currentorganization.WithContextOrganizationID(context.Background(), "0190a000-0000-7000-8000-000000000099")
	for _, tool := range svc.HelpTools("acc-1", "0190a000-0000-7000-8000-000000000022") {
		if tool.Schema().Name == "naoki_create_ticket" {
			if _, err := tool.Execute(ctx, call(map[string]any{"project_id": "pj-1", "name": "My ticket"})); err != nil {
				t.Fatal(err)
			}
		}
	}
	if spawns.last.OrganizationID != "0190a000-0000-7000-8000-000000000099" {
		t.Fatalf("spawn organization = %q", spawns.last.OrganizationID)
	}
}
