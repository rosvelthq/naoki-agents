package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// --- container/git/vcs/llm fakes ----------------------------------------

type fakeRuntime struct {
	mu          sync.Mutex
	createCfgs  []output.ContainerConfig
	starts      []string
	execCmds    [][]string
	stops       []string
	removes     []string
	createErr   error
	startErr    error
	execResult  output.ExecResult
	execErr     error
	nextID      int
}

func (f *fakeRuntime) Create(_ context.Context, cfg output.ContainerConfig) (string, error) {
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
	return f.execResult, f.execErr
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
func (f *fakeRuntime) CopyTo(context.Context, string, string, string) error   { return nil }
func (f *fakeRuntime) CopyFrom(context.Context, string, string, string) error { return nil }
func (f *fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}
func (f *fakeRuntime) List(context.Context, map[string]string) ([]output.ContainerInfo, error) {
	return nil, nil
}

type fakeGit struct {
	mu        sync.Mutex
	cloneURLs []string
	branches  []string
	dests     []string
	err       error
}

func (g *fakeGit) Clone(_ context.Context, url, branch, dest string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err != nil {
		return g.err
	}
	g.cloneURLs = append(g.cloneURLs, url)
	g.branches = append(g.branches, branch)
	g.dests = append(g.dests, dest)
	return os.MkdirAll(dest, 0o755)
}
func (g *fakeGit) Checkout(context.Context, string, string) error         { return nil }
func (g *fakeGit) StageAll(context.Context, string) error                 { return nil }
func (g *fakeGit) Commit(context.Context, string, string) (string, error) { return "", nil }
func (g *fakeGit) Push(context.Context, string, string) error             { return nil }
func (g *fakeGit) SetRemoteURL(context.Context, string, string) error     { return nil }
func (g *fakeGit) HasChanges(context.Context, string) (bool, error)       { return false, nil }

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

// --- domain repo fakes (topology resolution) -----------------------------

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
func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error { panic("unused") }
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
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, error) {
	panic("unused")
}
func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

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
func (*fakeTrackers) ListByOrganization(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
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
func (*fakeProjects) UpsertDirectives(context.Context, []project.Directive) error {
	panic("unused")
}
func (*fakeProjects) ListDirectives(context.Context, string, *project.DirectiveKind, int, int) ([]project.Directive, int, error) {
	panic("unused")
}
func (*fakeProjects) RemoveDirective(context.Context, string, string) error { panic("unused") }

type fakeLinks struct{ items []vcs.RepositoryLink }

func (f *fakeLinks) ListByProject(context.Context, string, string) ([]vcs.RepositoryLink, error) {
	return f.items, nil
}
func (*fakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { panic("unused") }
func (*fakeLinks) Remove(context.Context, string, string) error               { panic("unused") }
func (*fakeLinks) ExistsByRepoID(context.Context, string, string, int64) (bool, error) {
	panic("unused")
}

type fakeInstallations struct{ byID map[string]*vcs.Installation }

func (f *fakeInstallations) GetByID(_ context.Context, id string) (*vcs.Installation, error) {
	return f.byID[id], nil
}
func (*fakeInstallations) Upsert(context.Context, vcs.Installation) (string, error) {
	panic("unused")
}
func (*fakeInstallations) GetByExternalID(context.Context, vcs.ProviderKind, string) (*vcs.Installation, error) {
	panic("unused")
}
func (*fakeInstallations) Remove(context.Context, string) error { panic("unused") }

// --- helpers ----------------------------------------------------------------

type fixture struct {
	uc           *UseCase
	rt           *fakeRuntime
	git          *fakeGit
	prov         *fakeProvider
	llm          *llmStub
	root         string
	ticketsRepo  *fakeTickets
	links        *fakeLinks
}

const goodLLMResponse = `{
  "tickets": [
    {
      "ticket_id": "t-1",
      "complexity": "STANDARD",
      "confidence": 85,
      "summary": "Add CRUD endpoints for todos and a small UI.",
      "reasoning": "Single-repo project with clear acceptance criteria."
    }
  ]
}`

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	rt := &fakeRuntime{execResult: output.ExecResult{ExitCode: 0, Stdout: "tree-listing"}}
	git := &fakeGit{}
	prov := &fakeProvider{}
	reg := &fakeVCSRegistry{provider: prov}
	llm := &llmStub{response: goodLLMResponse}

	tk := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: ticket.StatusTodo,
		Name:        "Add todos",
		Description: "Build a CRUD app for todos.",
	}}
	tr := &fakeTrackers{t: &tickettracker.TicketTracker{ID: "tt-1", OrganizationID: "o-1"}}
	pr := &fakeProjects{summaries: []project.Summary{{ID: "p-1", Name: "P"}}}
	ln := &fakeLinks{items: []vcs.RepositoryLink{{
		ID: "l-1", OrganizationID: "o-1", ProjectID: "p-1",
		InstallationID: "inst-1", RepoFullName: "octocat/hello", DefaultBranch: "main",
	}}}
	in := &fakeInstallations{byID: map[string]*vcs.Installation{
		"inst-1": {ID: "inst-1", Provider: vcs.ProviderGitHub, ExternalID: "4242"},
	}}

	uc := NewUseCase(rt, git, reg, llm, tk, tr, pr, ln, in, Config{WorkspaceRoot: dir})
	return fixture{uc: uc, rt: rt, git: git, prov: prov, llm: llm, root: dir, ticketsRepo: tk, links: ln}
}


// --- tests ------------------------------------------------------------------

func TestExecute_HappyPath(t *testing.T) {
	f := newFixture(t)

	res, err := f.uc.Execute(context.Background(), Command{JobID: "job-1", TicketIDs: []string{"t-1"}})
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
	if te.TicketID != "t-1" || te.Complexity != ticket.ComplexityStandard || te.Confidence != 85 {
		t.Errorf("evaluation wrong: %+v", te)
	}
	if !strings.Contains(te.Summary, "CRUD") {
		t.Errorf("summary missing content: %q", te.Summary)
	}
	if len(res.RepoKeys) != 1 || res.RepoKeys[0] != "octocat/hello" {
		t.Errorf("RepoKeys = %v", res.RepoKeys)
	}

	// One container per repo, but exactly ONE LLM call across all repos.
	if len(f.rt.createCfgs) != 1 {
		t.Fatalf("create calls = %d", len(f.rt.createCfgs))
	}
	if len(f.llm.calls) != 1 {
		t.Fatalf("llm calls = %d (must be one per job, not per repo)", len(f.llm.calls))
	}

	cfg := f.rt.createCfgs[0]
	if len(cfg.Mounts) != 1 || !cfg.Mounts[0].ReadOnly || cfg.Mounts[0].ContainerPath != "/workspace" {
		t.Errorf("mount wrong: %+v", cfg.Mounts)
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

	// Workspace wiped after Execute.
	if _, err := os.Stat(filepath.Join(f.root, "job-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("workspace not cleaned: %v", err)
	}

	// User prompt mentions ticket and repo.
	user := f.llm.calls[0].msgs[1].Content
	if !strings.Contains(user, "octocat/hello") || !strings.Contains(user, "t-1") {
		t.Errorf("user prompt missing ticket or repo key: %q", user)
	}

	// Clone URL passed to git.
	if len(f.git.cloneURLs) != 1 || !strings.Contains(f.git.cloneURLs[0], "github.com/octocat/hello") {
		t.Errorf("clone url wrong: %v", f.git.cloneURLs)
	}

	// Container cleaned up.
	if len(f.rt.removes) != 1 {
		t.Errorf("expected Remove to be called once, got %d", len(f.rt.removes))
	}
}

func TestExecute_AllOrNone_CloneFails(t *testing.T) {
	f := newFixture(t)
	f.git.err = errors.New("clone boom")

	_, err := f.uc.Execute(context.Background(), Command{JobID: "job-2", TicketIDs: []string{"t-1"}})
	if err == nil {
		t.Fatal("expected error when any repo fails")
	}
	if !strings.Contains(err.Error(), "clone") {
		t.Errorf("error should mention clone failure, got: %v", err)
	}
	// LLM must NOT have been called when prep fails.
	if len(f.llm.calls) != 0 {
		t.Errorf("llm called despite prep failure: %d", len(f.llm.calls))
	}
}

func TestExecute_RejectsInvalidTicketCount(t *testing.T) {
	f := newFixture(t)
	// v1 requires exactly one ticket; the adapter layer is responsible
	// for decoding job.Payload into TicketIDs, but the use case still
	// defends its own invariant.
	_, err := f.uc.Execute(context.Background(), Command{JobID: "j"})
	if err == nil {
		t.Fatal("expected error on empty TicketIDs")
	}
}

func TestExecute_CreateFailureIsCrashClass(t *testing.T) {
	f := newFixture(t)
	f.rt.createErr = output.ErrRuntimeUnavailable
	_, err := f.uc.Execute(context.Background(), Command{JobID: "j3", TicketIDs: []string{"t-1"}})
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
	f.links.items = append(f.links.items, vcs.RepositoryLink{
		ID: "l-2", OrganizationID: "o-1", ProjectID: "p-1",
		InstallationID: "inst-1", RepoFullName: "octocat/world", DefaultBranch: "main",
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := f.uc.Execute(ctx, Command{JobID: "j4", TicketIDs: []string{"t-1"}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	f := newFixture(t)
	f.ticketsRepo.t = nil
	_, err := f.uc.Execute(context.Background(), Command{JobID: "j", TicketIDs: []string{"t-1"}})
	if err == nil {
		t.Fatal("expected ticket-not-found error")
	}
}

func TestExecute_LLMReturnsBadJSON_BubbleAsToolError(t *testing.T) {
	f := newFixture(t)
	f.llm.response = "no JSON here"
	_, err := f.uc.Execute(context.Background(), Command{JobID: "j5", TicketIDs: []string{"t-1"}})
	if err == nil {
		t.Fatal("expected parse error")
	}
	if errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Error("parse error must NOT be crash-class")
	}
}

func TestSystemPromptGolden(t *testing.T) {
	const want = "You are Naoki, an agent evaluating a code repository."
	if !strings.HasPrefix(systemPrompt, want) {
		t.Errorf("system prompt drift; got prefix %q",
			systemPrompt[:minInt(len(systemPrompt), len(want)+20)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
