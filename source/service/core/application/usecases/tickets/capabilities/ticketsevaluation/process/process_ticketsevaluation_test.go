package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	workeractivitylib "naokiagents/service/core/application/library/workeractivity"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/application/usecases/testutil"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeCreateConfig struct {
	Image       string
	Mounts      []output.Mount
	Env         map[string]string
	Labels      map[string]string
	NetworkMode output.NetworkMode
	JobID       string
}

type fakeRuntime struct {
	mu            sync.Mutex
	createCfgs    []fakeCreateConfig
	starts        []string
	execCmds      [][]string
	stops         []string
	removes       []string
	createErr     error
	startErr      error
	execResult    output.ExecResult   // fallback for all execs
	execResultSeq []output.ExecResult // consumed in order before falling back
	execErr       error
	nextID        int
}

func (f *fakeRuntime) Create(_ context.Context, cfg fakeCreateConfig) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return "", f.createErr
	}
	f.nextID++
	f.createCfgs = append(f.createCfgs, cfg)
	return fmt.Sprintf("cid-%d", f.nextID), nil
}
func (f *fakeRuntime) Start(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.starts = append(f.starts, id)
	return nil
}
func (f *fakeRuntime) Exec(_ context.Context, _ string, cmd []string, _ string) (output.ExecResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execCmds = append(f.execCmds, cmd)
	if f.execErr != nil {
		return output.ExecResult{}, f.execErr
	}
	if len(f.execResultSeq) > 0 {
		r := f.execResultSeq[0]
		f.execResultSeq = f.execResultSeq[1:]
		return r, nil
	}
	return f.execResult, nil
}
func (f *fakeRuntime) Stop(_ context.Context, id string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops = append(f.stops, id)
	return nil
}
func (f *fakeRuntime) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removes = append(f.removes, id)
	return nil
}
func (f *fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}

type evalEnvironmentsProvider struct{ rt *fakeRuntime }

func (p *evalEnvironmentsProvider) NewGroup() output.EnvironmentsGroup { return &evalGroup{rt: p.rt} }
func (*evalEnvironmentsProvider) List(context.Context, map[string]string) ([]output.ListedEnvironment, error) {
	return nil, nil
}
func (*evalEnvironmentsProvider) Remove(context.Context, string) error { return nil }
func (*evalEnvironmentsProvider) PruneOrphanJobNetworks(context.Context) error {
	return nil
}
func (*evalEnvironmentsProvider) ExecContainer(context.Context, string, []string, string) (output.ExecResult, error) {
	return output.ExecResult{}, nil
}
func (*evalEnvironmentsProvider) CopyPath(context.Context, string, string, string) error { return nil }

func (*evalEnvironmentsProvider) ContainerReachableAddr(context.Context, string, string, int) (string, error) {
	return "127.0.0.1:8080", nil
}
func (*evalEnvironmentsProvider) Close() error { return nil }

type evalGroup struct {
	rt   *fakeRuntime
	mu   sync.Mutex
	envs map[string]*evalEnv
}

func (g *evalGroup) Boot(ctx context.Context, key string, cfg output.EnvironmentConfig) (output.Environment, error) {
	labels := cfg.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	labels["naoki.workspace"] = key
	id, err := g.rt.Create(ctx, fakeCreateConfig{
		Image: cfg.Image, Mounts: cfg.Mounts, Env: cfg.Env,
		Labels: labels, NetworkMode: cfg.NetworkMode, JobID: cfg.JobID,
	})
	if err != nil {
		return nil, err
	}
	if err := g.rt.Start(ctx, id); err != nil {
		return nil, err
	}
	env := &evalEnv{rt: g.rt, id: id}
	g.mu.Lock()
	if g.envs == nil {
		g.envs = make(map[string]*evalEnv)
	}
	g.envs[key] = env
	g.mu.Unlock()
	return env, nil
}

func (g *evalGroup) Get(key string) (output.Environment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	env, ok := g.envs[key]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return env, nil
}

func (g *evalGroup) Environments() map[string]output.Environment {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]output.Environment, len(g.envs))
	for k, v := range g.envs {
		out[k] = v
	}
	return out
}

func (g *evalGroup) Release(key string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.envs, key)
	return nil
}

func (g *evalGroup) Disconnect() error {
	g.mu.Lock()
	envs := make([]*evalEnv, 0, len(g.envs))
	for _, e := range g.envs {
		envs = append(envs, e)
	}
	g.envs = make(map[string]*evalEnv)
	g.mu.Unlock()
	for _, e := range envs {
		_ = e.Disconnect()
	}
	return nil
}

type evalEnv struct {
	rt *fakeRuntime
	id string
}

func (e *evalEnv) Name() string                     { return e.id }
func (e *evalEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *evalEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *evalEnv) Exec(ctx context.Context, cmd []string, wd string) (output.ExecResult, error) {
	return e.rt.Exec(ctx, e.id, cmd, wd)
}
func (e *evalEnv) Disconnect() error {
	_ = e.rt.Stop(context.Background(), e.id, time.Second)
	return e.rt.Remove(context.Background(), e.id)
}

type fakeVCSRegistry struct {
	provider output.VCSProvider
	err      error
}

func (r *fakeVCSRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return r.provider, r.err
}

type fakeProvider struct {
	cloneURL string
	cloneErr error
}

var _ output.VCSProvider = (*fakeProvider)(nil)

func (p *fakeProvider) InstallationCloneURL(_ context.Context, owner, repo string) (string, error) {
	if p.cloneErr != nil {
		return "", p.cloneErr
	}
	if p.cloneURL != "" {
		return p.cloneURL, nil
	}
	return fmt.Sprintf("https://x-access-token:secret@github.com/%s/%s.git", owner, repo), nil
}

func (*fakeProvider) GetDefaultBranch(context.Context, string, string) (string, error) {
	panic("unused")
}
func (*fakeProvider) CreateBranch(context.Context, string, string, string, string) error {
	panic("unused")
}
func (*fakeProvider) DeleteBranch(context.Context, string, string, string) error { panic("unused") }
func (*fakeProvider) GetLatestCommit(context.Context, string, string, string) (*vcs.Commit, error) {
	panic("unused")
}
func (*fakeProvider) CreatePR(context.Context, string, string, vcs.CreatePRInput) (*vcs.PullRequest, error) {
	panic("unused")
}
func (*fakeProvider) UpdatePR(context.Context, string, string, int, vcs.UpdatePRInput) error {
	panic("unused")
}
func (*fakeProvider) MergePR(context.Context, string, string, int, vcs.MergeMethod) error {
	panic("unused")
}
func (*fakeProvider) ClosePR(context.Context, string, string, int) error { panic("unused") }
func (*fakeProvider) ListOpenPullRequests(context.Context, string, string, output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	panic("unused")
}
func (*fakeProvider) ListPRFiles(context.Context, string, string, int) ([]vcs.PRFile, error) {
	panic("unused")
}
func (*fakeProvider) CreateReview(context.Context, string, string, int, vcs.CreateReviewInput) error {
	panic("unused")
}
func (*fakeProvider) ListReviews(context.Context, string, string, int) ([]vcs.Review, error) {
	panic("unused")
}
func (*fakeProvider) ReplyToReviewComment(context.Context, string, string, int, int64, string) error {
	panic("unused")
}
func (*fakeProvider) GetIssue(context.Context, string, string, int) (*vcs.Issue, error) {
	panic("unused")
}
func (*fakeProvider) ListIssueComments(context.Context, string, string, int) ([]vcs.IssueComment, error) {
	panic("unused")
}
func (*fakeProvider) CreateIssueComment(context.Context, string, string, int, string) (*vcs.IssueComment, error) {
	panic("unused")
}
func (*fakeProvider) ListTree(context.Context, string, string, string, string, bool) ([]vcs.TreeEntry, error) {
	panic("unused")
}
func (*fakeProvider) GetFileContent(context.Context, string, string, string, string) ([]byte, error) {
	panic("unused")
}
func (*fakeProvider) TarballAt(context.Context, string, string, string) (io.ReadCloser, error) {
	panic("unused")
}
func (*fakeProvider) ArchiveURLAt(context.Context, string, string, string) (string, error) { return "", nil }

func (*fakeProvider) CreateRepository(context.Context, string, vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	panic("unused")
}
func (*fakeProvider) GetPR(_ context.Context, _, _ string, _ int) (*vcs.PullRequest, error) {
	panic("unused")
}

type llmStub struct {
	mu       sync.Mutex
	calls    []stubCall
	response string
	err      error
}
type stubCall struct {
	msgs []output.LLMMessage
	opts output.LLMCompleteOptions
}

func (l *llmStub) Complete(_ context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, stubCall{msgs: msgs, opts: opts})
	if l.err != nil {
		return output.LLMCompleteResult{}, l.err
	}
	return output.LLMCompleteResult{Content: l.response}, nil
}

func (l *llmStub) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, errors.New("unused")
}

func (l *llmStub) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type loopStub struct {
	calls    int
	response string
}

func (l *loopStub) Run(_ context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	l.calls++
	body := l.response
	if strings.TrimSpace(body) == "" {
		payload := map[string]any{
			"tickets": []map[string]any{{
				"ticket_id":  "t-1",
				"effort":     "MODERATE",
				"verdict":    "EXECUTE",
				"confidence": 85,
				"summary":    "Add CRUD endpoints for todos and a small UI.",
				"reasoning":  "Single-repo project with clear acceptance criteria.",
			}},
		}
		raw, _ := json.Marshal(payload)
		body = string(raw)
	}
	return agentloopsvc.RunResult{
		StopReason:   agentloopsvc.StopDone,
		FinalMessage: body,
	}, nil
}

type fakeTickets struct{ t *ticket.Ticket }

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	return f.t, nil
}
func (*fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*fakeTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(context.Context, string, ticket.Kind, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*fakeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type fakeTrackers struct{ t *tickettracker.TicketTracker }

func (f *fakeTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	return f.t, nil
}
func (*fakeTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (*fakeTrackers) Update(context.Context, tickettracker.TicketTracker) error { panic("unused") }
func (*fakeTrackers) Delete(context.Context, string) error                      { panic("unused") }
func (*fakeTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}

type fakeProjects struct{ summaries []project.Summary }

func (f *fakeProjects) List(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
	return f.summaries, len(f.summaries), nil
}
func (*fakeProjects) Create(context.Context, project.Project) (string, error) { panic("unused") }
func (*fakeProjects) GetByID(context.Context, string, string) (*project.Project, error) {
	panic("unused")
}
func (*fakeProjects) Delete(context.Context, string, string) error { panic("unused") }

type fakeLinks struct{ items []vcs.RepositoryLinkWithRepo }

func (f *fakeLinks) ListByProject(_ context.Context, _ string) ([]vcs.RepositoryLink, error) {
	out := make([]vcs.RepositoryLink, len(f.items))
	for i, it := range f.items {
		out[i] = it.Link
	}
	return out, nil
}
func (f *fakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return f.items, nil
}
func (*fakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { panic("unused") }
func (*fakeLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, nil
}
func (*fakeLinks) Remove(context.Context, string) error { panic("unused") }
func (*fakeLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	panic("unused")
}
func (*fakeLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	panic("unused")
}
func (*fakeLinks) UpdateDefaultBranch(context.Context, string, string) error { panic("unused") }
func (*fakeLinks) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (*fakeLinks) ListProjectIDsByRepositoryID(context.Context, string) ([]string, error) {
	return nil, nil
}

type fakeInstallations struct{ byID map[string]*vcs.Installation }

func (f *fakeInstallations) GetByID(_ context.Context, id string) (*vcs.Installation, error) {
	return f.byID[id], nil
}
func (*fakeInstallations) Upsert(context.Context, vcs.Installation) (string, error) {
	panic("unused")
}
func (*fakeInstallations) GetByInstallationRID(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
	panic("unused")
}
func (*fakeInstallations) Remove(context.Context, string) error { panic("unused") }

type fixture struct {
	uc          *UseCase
	rt          *fakeRuntime
	prov        *fakeProvider
	llm         *llmStub
	loop        *loopStub
	ticketsRepo *fakeTickets
	links       *fakeLinks
}

const goodLLMResponse = `{
  "tickets": [
    {
      "ticket_id": "t-1",
      "effort": "MODERATE",
      "verdict": "EXECUTE",
      "confidence": 85,
      "summary": "Add CRUD endpoints for todos and a small UI.",
      "reasoning": "Single-repo project with clear acceptance criteria."
    }
  ]
}`

func newFixture(t *testing.T) fixture {
	t.Helper()
	rt := &fakeRuntime{execResult: output.ExecResult{ExitCode: 0, Stdout: "tree-listing"}}
	prov := &fakeProvider{}
	reg := &fakeVCSRegistry{provider: prov}
	llm := &llmStub{response: goodLLMResponse}
	loop := &loopStub{}

	naokiID := agent.FullstackAgentID
	tk := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: ticket.StatusToDo,
		Name:            "Add todos",
		Description:     "Build a CRUD app for todos.",
		AssignedAgentID: &naokiID,
	}}
	tr := &fakeTrackers{t: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "p-1", OrganizationID: "org-1"}}
	ln := &fakeLinks{items: []vcs.RepositoryLinkWithRepo{{
		Link:       vcs.RepositoryLink{ID: "l-1", ProjectID: "p-1", RepositoryID: "repo-1"},
		Repository: vcs.Repository{ID: "repo-1", InstallationID: "inst-1", RepositoryRID: 100, FullName: "octocat/hello", DefaultBranch: "main"},
	}}}
	in := &fakeInstallations{byID: map[string]*vcs.Installation{
		"inst-1": {ID: "inst-1", Provider: vcs.ProviderGitHub, InstallationRID: "4242"},
	}}

	orgAgents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			return &organization.Agent{
				ID: id, Name: "Naoki", Description: "Fullstack agent",
				Status: organization.AgentStatusActive,
			}, nil
		},
	}
	orgDirectives := &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(context.Context) ([]organization.Directive, error) {
			return nil, nil
		},
	}
	resolver := promptresolver.NewService(orgAgents, &testutil.MockOrgSkillRepository{}, orgDirectives)
	uc := NewUseCase(&evalEnvironmentsProvider{rt: rt}, reg, loop, broadcastutil.NoopBroadcast, workeractivitylib.Noop, llm, nil, nil, tk, tr, nil, nil, ln, in, nil, nil, resolver, nil, nil)
	return fixture{uc: uc, rt: rt, prov: prov, llm: llm, loop: loop, ticketsRepo: tk, links: ln}
}

func (f fixture) command(jobID string, ticketIDs ...string) Command {
	return Command{JobID: jobID, TicketIDs: ticketIDs}
}

func TestExecute_HappyPath(t *testing.T) {
	f := newFixture(t)

	res, err := f.uc.Execute(context.Background(), f.command("job-1", "t-1"))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.JobID != "job-1" {
		t.Errorf("JobID = %q", res.JobID)
	}
	if len(res.Tickets) != 1 {
		t.Fatalf("Tickets = %d", len(res.Tickets))
	}
	te := res.Tickets[0]
	if te.TicketID != "t-1" || te.Effort != ticket.EffortModerate || te.Verdict != ticket.VerdictExecute || te.Confidence != 85 {
		t.Errorf("evaluation wrong: %+v", te)
	}
	if !strings.Contains(te.Summary, "CRUD") {
		t.Errorf("summary missing content: %q", te.Summary)
	}
	if len(res.RepoKeys) != 1 || res.RepoKeys[0] != "octocat/hello" {
		t.Errorf("RepoKeys = %v", res.RepoKeys)
	}

	// One environment per repo, but exactly ONE loop call across all repos.
	if len(f.rt.createCfgs) != 1 {
		t.Fatalf("create calls = %d", len(f.rt.createCfgs))
	}
	if f.loop.calls != 1 {
		t.Fatalf("loop calls = %d (must be one per job, not per repo)", f.loop.calls)
	}

	cfg := f.rt.createCfgs[0]
	// Workspace must be ephemeral — no host bind mount for the repo tree.
	if len(cfg.Mounts) != 1 || !cfg.Mounts[0].Ephemeral || cfg.Mounts[0].HostPath != "" {
		t.Errorf("workspace mount must be ephemeral (no HostPath), got: %+v", cfg.Mounts)
	}
	if cfg.Mounts[0].Path != "/workspace" {
		t.Errorf("workspace path wrong: %q", cfg.Mounts[0].Path)
	}
	for k, v := range cfg.Env {
		if strings.Contains(v, "x-access-token") || strings.Contains(strings.ToUpper(k), "TOKEN") {
			t.Errorf("token leaked into env %q=%q", k, v)
		}
		if strings.Contains(v, "github.com") {
			t.Errorf("clone URL leaked into env %q=%q", k, v)
		}
	}
	if cfg.Labels["naoki.job_id"] != "job-1" || cfg.JobID != "job-1" {
		t.Errorf("job id label/field wrong: %v / %q", cfg.Labels, cfg.JobID)
	}

	// ensureVCSToolInstalled must run before clone (exec sequence: vcs install, clone, inventory).
	var foundVCSInstall, foundClone bool
	for _, cmd := range f.rt.execCmds {
		if len(cmd) == 3 && cmd[0] == "/bin/sh" && cmd[1] == "-c" && strings.Contains(cmd[2], "apk") {
			foundVCSInstall = true
		}
		if len(cmd) >= 3 && cmd[0] == "git" && cmd[1] == "clone" {
			foundClone = true
			cloneURLArg := cmd[len(cmd)-2]
			if !strings.Contains(cloneURLArg, "github.com/octocat/hello") {
				t.Errorf("clone exec URL wrong: %q", cloneURLArg)
			}
		}
	}
	if !foundVCSInstall {
		t.Errorf("expected ensureVCSToolInstalled exec, got: %v", f.rt.execCmds)
	}
	if !foundClone {
		t.Errorf("expected git clone exec inside environment, got: %v", f.rt.execCmds)
	}

	// Environment cleaned up.
	if len(f.rt.removes) != 1 {
		t.Errorf("expected Remove to be called once, got %d", len(f.rt.removes))
	}
}

// TestExecute_NoHostBindMount verifies that no host HostPath bind mount is
// used for the workspace, so that reintroducing one would cause test failure.
func TestExecute_NoHostBindMount(t *testing.T) {
	f := newFixture(t)
	_, err := f.uc.Execute(context.Background(), f.command("job-nbm", "t-1"))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for _, cfg := range f.rt.createCfgs {
		for _, m := range cfg.Mounts {
			if m.HostPath != "" {
				t.Errorf("host bind mount found in create config: HostPath=%q Path=%q", m.HostPath, m.Path)
			}
		}
	}
}

func TestExecute_AllOrNone_CloneFails(t *testing.T) {
	f := newFixture(t)
	// ensureVCSToolInstalled; clear workspace mount; ls-remote finds no exec branch; git clone fails.
	f.rt.execResultSeq = []output.ExecResult{
		{ExitCode: 0},
		{ExitCode: 0},
		{ExitCode: 0, Stdout: ""},
		{ExitCode: 128, Stderr: "fatal: repository not found"},
	}

	_, err := f.uc.Execute(context.Background(), f.command("job-2", "t-1"))
	if err == nil {
		t.Fatal("expected error when any repo fails")
	}
	if !strings.Contains(err.Error(), "clone") {
		t.Errorf("error should mention clone failure, got: %v", err)
	}
	// Loop must NOT run when prep fails.
	if f.loop.calls != 0 {
		t.Errorf("loop called despite prep failure: %d", f.loop.calls)
	}
}

func TestExecute_AllOrNone_VCSInstallFails(t *testing.T) {
	f := newFixture(t)
	// ensureVCSToolInstalled itself fails (e.g. no network, no package manager).
	f.rt.execResultSeq = []output.ExecResult{
		{ExitCode: 1, Stderr: "no supported package manager"},
	}

	_, err := f.uc.Execute(context.Background(), f.command("job-3", "t-1"))
	if err == nil {
		t.Fatal("expected error when vcs install fails")
	}
	if !strings.Contains(err.Error(), "vcs tool") {
		t.Errorf("error should mention vcs tool, got: %v", err)
	}
	if f.loop.calls != 0 {
		t.Errorf("loop called despite prep failure: %d", f.loop.calls)
	}
}

func TestExecute_RejectsInvalidTicketCount(t *testing.T) {
	f := newFixture(t)
	_, err := f.uc.Execute(context.Background(), f.command("j"))
	if err == nil {
		t.Fatal("expected error on empty TicketIDs")
	}
}

func TestExecute_CreateFailureIsCrashClass(t *testing.T) {
	f := newFixture(t)
	f.rt.createErr = output.ErrRuntimeUnavailable
	_, err := f.uc.Execute(context.Background(), f.command("j3", "t-1"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Errorf("error must wrap ErrRuntimeUnavailable so worker treats as crash-class, got: %v", err)
	}
}

func TestExecute_CancelBetweenRepos(t *testing.T) {
	f := newFixture(t)
	// Two repos so we can cancel after the first.
	f.links.items = append(f.links.items, vcs.RepositoryLinkWithRepo{
		Link:       vcs.RepositoryLink{ID: "l-2", ProjectID: "p-1", RepositoryID: "repo-2"},
		Repository: vcs.Repository{ID: "repo-2", InstallationID: "inst-1", RepositoryRID: 101, FullName: "octocat/world", DefaultBranch: "main"},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := f.uc.Execute(ctx, f.command("j4", "t-1"))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	f := newFixture(t)
	f.ticketsRepo.t = nil
	_, err := f.uc.Execute(context.Background(), f.command("j", "t-1"))
	if err == nil {
		t.Fatal("expected ticket-not-found error")
	}
}

func TestExecute_LLMReturnsBadJSON_BubbleAsToolError(t *testing.T) {
	f := newFixture(t)
	f.loop.response = "no JSON here"
	_, err := f.uc.Execute(context.Background(), f.command("j5", "t-1"))
	if err == nil {
		t.Fatal("expected parse error")
	}
	if errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Error("parse error must NOT be crash-class")
	}
}

func TestSystemPromptGolden(t *testing.T) {
	const want = "You are Naoki, an agent evaluating a code repository."
	if !strings.HasPrefix(proclib.SystemPrompt, want) {
		t.Errorf("system prompt drift; got prefix %q",
			proclib.SystemPrompt[:minInt(len(proclib.SystemPrompt), len(want)+20)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type wireOnStartSpy struct {
	called bool
}

func (s *wireOnStartSpy) AnalyzeDependencies(context.Context, string) (dependencyanalyzer.AnalyzeResult, error) {
	return dependencyanalyzer.AnalyzeResult{}, nil
}
func (s *wireOnStartSpy) ApplyBlocker(context.Context, string, dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (s *wireOnStartSpy) ApplySuggestions(context.Context, string, string, []dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (s *wireOnStartSpy) BeforeMoveToInProgress(context.Context, string) error { return nil }
func (s *wireOnStartSpy) WireOnStart(context.Context, string, string) error {
	s.called = true
	return nil
}
func (s *wireOnStartSpy) PreflightCheck(context.Context, string, string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}
func (s *wireOnStartSpy) PostPublishCheck(context.Context, string, string, []string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}

func TestExecute_DoesNotWireOnStart(t *testing.T) {
	spy := &wireOnStartSpy{}
	f := newFixture(t)
	f.uc = NewUseCase(
		&evalEnvironmentsProvider{rt: f.rt},
		&fakeVCSRegistry{provider: f.prov},
		f.loop,
		broadcastutil.NoopBroadcast,
		workeractivitylib.Noop,
		f.llm,
		nil,
		nil,
		f.ticketsRepo,
		&fakeTrackers{t: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "p-1", OrganizationID: "org-1"}},
		nil,
		nil,
		f.links,
		&fakeInstallations{byID: map[string]*vcs.Installation{
			"inst-1": {ID: "inst-1", Provider: vcs.ProviderGitHub, InstallationRID: "4242"},
		}},
		nil,
		spy,
		promptresolver.NewService(
			&testutil.MockOrgAgentRepository{
				GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
					return &organization.Agent{ID: id, Name: "Naoki", Status: organization.AgentStatusActive}, nil
				},
			},
			&testutil.MockOrgSkillRepository{},
			&testutil.MockOrgDirectiveRepository{ListByOrganizationFn: func(context.Context) ([]organization.Directive, error) {
				return nil, nil
			}},
		),
		nil,
		nil,
	)
	if _, err := f.uc.Execute(context.Background(), f.command("job-wire", "t-1")); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if spy.called {
		t.Fatal("evaluation process must not call WireOnStart")
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
