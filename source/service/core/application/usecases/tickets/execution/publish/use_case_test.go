package publish

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// fakeTickets mirrors the evaluation/publish fake; only the methods the
// use case touches are real.
type fakeTickets struct {
	mu         sync.Mutex
	t          *ticket.Ticket
	threads    []ticket.Thread
	messages   map[string][]ticket.Message
	createMsgs int
	createTs   int
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	cp := *f.t
	return &cp, nil
}
func (f *fakeTickets) ListThreads(_ context.Context, ticketID string, _, _ int) ([]ticket.Thread, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ticket.Thread
	for _, th := range f.threads {
		if th.TicketID == ticketID {
			out = append(out, th)
		}
	}
	return out, len(out), nil
}
func (f *fakeTickets) CreateThread(_ context.Context, t ticket.Thread) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createTs++
	t.ID = "th-new"
	f.threads = append(f.threads, t)
	return t.ID, nil
}
func (f *fakeTickets) ListMessages(_ context.Context, threadID string, _, _ int) ([]ticket.Message, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	msgs := f.messages[threadID]
	return msgs, len(msgs), nil
}
func (f *fakeTickets) CreateMessage(_ context.Context, m ticket.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createMsgs++
	if f.messages == nil {
		f.messages = map[string][]ticket.Message{}
	}
	m.ID = "msg-new"
	f.messages[m.ThreadID] = append(f.messages[m.ThreadID], m)
	return m.ID, nil
}

// Unused TicketRepository methods.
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
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) RemoveRelation(context.Context, string) error         { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}

// fakeExecutions records workspace-outcome PR updates.
type fakeExecutions struct {
	mu      sync.Mutex
	updates []prUpdate // one per UpdateWorkspaceOutcomePR call
}

type prUpdate struct {
	OutcomeID string
	PRNumber  int
}

func (*fakeExecutions) Update(context.Context, ticketexecution.Attempt) error {
	panic("unused")
}
func (*fakeExecutions) Create(context.Context, ticketexecution.Attempt) (string, error) {
	panic("unused")
}
func (*fakeExecutions) GetLatestForTicket(context.Context, string) (*ticketexecution.Attempt, error) {
	panic("unused")
}
func (*fakeExecutions) ListRunningStartedBefore(context.Context, time.Time) ([]ticketexecution.Attempt, error) {
	panic("unused")
}
func (*fakeExecutions) InsertWorkspaceOutcome(context.Context, ticketexecution.WorkspaceOutcome) (string, error) {
	panic("unused")
}
func (f *fakeExecutions) UpdateWorkspaceOutcomePR(_ context.Context, outcomeID string, prNumber int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, prUpdate{OutcomeID: outcomeID, PRNumber: prNumber})
	return nil
}
func (*fakeExecutions) ListWorkspaceOutcomes(context.Context, string) ([]ticketexecution.WorkspaceOutcome, error) {
	panic("unused")
}

// fakeProvider records VCS calls. Implements all of [output.VCSProvider]
// so the registry can return it without further plumbing.
type fakeProvider struct {
	mu        sync.Mutex
	creates   []vcs.CreatePRInput
	updates   []vcs.UpdatePRInput
	createErr error
	updateErr error
	prNumber  int
	prURL     string
}

func (p *fakeProvider) CreatePR(_ context.Context, owner, repo string, in vcs.CreatePRInput) (*vcs.PullRequest, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.createErr != nil {
		return nil, p.createErr
	}
	p.creates = append(p.creates, in)
	num := p.prNumber
	if num == 0 {
		num = 42
	}
	url := p.prURL
	if url == "" {
		url = "https://github.com/" + owner + "/" + repo + "/pull/42"
	}
	return &vcs.PullRequest{Number: num, HTMLURL: url, BaseBranch: in.BaseBranch, HeadBranch: in.HeadBranch, Title: in.Title, Body: in.Body, State: vcs.PRStateDraft}, nil
}
func (p *fakeProvider) UpdatePR(_ context.Context, _ string, _ string, _ int, in vcs.UpdatePRInput) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.updateErr != nil {
		return p.updateErr
	}
	p.updates = append(p.updates, in)
	return nil
}

// remaining VCSProvider methods are unused by publish.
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
func (*fakeProvider) InstallationCloneURL(context.Context, string, string) (string, error) {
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

type fakeRegistry struct {
	provider output.VCSProvider
	asked    []string
	err      error
}

func (r *fakeRegistry) ForInstallation(_ context.Context, id string) (output.VCSProvider, error) {
	r.asked = append(r.asked, id)
	if r.err != nil {
		return nil, r.err
	}
	return r.provider, nil
}

func seed() (*fakeTickets, *fakeExecutions, *fakeProvider, *fakeRegistry, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", Name: "Add feature"}}
	fe := &fakeExecutions{}
	fp := &fakeProvider{prNumber: 7, prURL: "https://github.com/acme/repo/pull/7"}
	fr := &fakeRegistry{provider: fp}
	uc := NewUseCase(ft, fe, fr, nil)
	return ft, fe, fp, fr, uc
}

func makeAttempt(status ticketexecution.Status) ticketexecution.Attempt {
	completed := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	return ticketexecution.Attempt{
		ID:             "att-1",
		TicketID:       "t-1",
		JobID:          "job-X",
		Status:         status,
		IterationCount: 4,
		TokensUsed:     1234,
		CostUSD:        0.42,
		StoppedReason:  ticketexecution.StoppedReasonDone,
		CompletedAt:    &completed,
	}
}

func makeOutcome() ticketexecution.WorkspaceOutcome {
	return ticketexecution.WorkspaceOutcome{
		ID:           "ow-1",
		AttemptID:    "att-1",
		RepositoryID: "repo-1",
		BranchName:   "naoki/exec/t-1/1",
		BaseSHA:      "deadbeef",
		HeadSHA:      "cafebabe",
		Diff:         "diff",
	}
}

func makeCmd(att ticketexecution.Attempt) Command {
	return makeCmdWithOutcomes(att, []ticketexecution.WorkspaceOutcome{makeOutcome()})
}

func makeCmdWithOutcomes(att ticketexecution.Attempt, outcomes []ticketexecution.WorkspaceOutcome) Command {
	routes := make([]processexecution.WorkspacePublishRoute, len(outcomes))
	for i := range outcomes {
		routes[i] = processexecution.WorkspacePublishRoute{
			RepoKey:        "acme/repo",
			BaseBranch:     "main",
			InstallationID: "inst-1",
		}
	}
	return Command{JobID: "job-X", Result: processexecution.Result{
		JobID:         "job-X",
		Attempt:       att,
		Outcomes:      outcomes,
		PublishRoutes: routes,
		FinalMessage:  "all good",
	}}
}

func TestExecute_Succeeded_OpensPRAndComments(t *testing.T) {
	ft, fe, fp, fr, uc := seed()
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.PRs) != 1 || resp.PRs[0].Number != 7 {
		t.Errorf("PRs = %+v, want one entry with Number=7", resp.PRs)
	}
	if len(fp.creates) != 1 {
		t.Fatalf("CreatePR calls = %d, want 1", len(fp.creates))
	}
	cr := fp.creates[0]
	if cr.HeadBranch != "naoki/exec/t-1/1" || cr.BaseBranch != "main" {
		t.Errorf("PR branches wrong: %+v", cr)
	}
	if !strings.Contains(cr.Body, Marker("att-1")) {
		t.Errorf("PR body missing marker:\n%s", cr.Body)
	}
	if !strings.HasPrefix(cr.Title, "[naoki] ") {
		t.Errorf("title prefix: %q", cr.Title)
	}
	if len(fe.updates) != 1 || fe.updates[0].OutcomeID != "ow-1" || fe.updates[0].PRNumber != 7 {
		t.Errorf("workspace outcome PRNumber not persisted: %+v", fe.updates)
	}
	if ft.createMsgs != 1 {
		t.Errorf("CreateMessage calls = %d, want 1", ft.createMsgs)
	}
	msg := ft.messages["th-new"][0]
	if !HasMarkerForAttempt(msg.Message, "att-1") {
		t.Errorf("tracker comment missing marker:\n%s", msg.Message)
	}
	if !strings.Contains(msg.Message, "https://github.com/acme/repo/pull/7") {
		t.Errorf("tracker comment missing PR URL:\n%s", msg.Message)
	}
	if len(fr.asked) != 1 || fr.asked[0] != "inst-1" {
		t.Errorf("registry calls = %+v", fr.asked)
	}
}

func TestExecute_Idempotent_UpdatesExistingPR(t *testing.T) {
	ft, fe, fp, _, uc := seed()
	att := makeAttempt(ticketexecution.StatusSucceeded)

	// First call opens.
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err != nil {
		t.Fatal(err)
	}
	// Replay: simulate the worker passing the outcome back with PRNumber
	// already set (mirrors publish having persisted it on the prior call).
	pr := 7
	o := makeOutcome()
	o.PRNumber = &pr
	if _, err := uc.Execute(context.Background(), makeCmdWithOutcomes(att, []ticketexecution.WorkspaceOutcome{o})); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(fp.creates) != 1 {
		t.Errorf("expected one CreatePR across replays, got %d", len(fp.creates))
	}
	if len(fp.updates) != 1 {
		t.Errorf("expected one UpdatePR on replay, got %d", len(fp.updates))
	}
	if ft.createMsgs != 1 {
		t.Errorf("tracker comment must be created exactly once, got %d", ft.createMsgs)
	}
	if len(fe.updates) != 2 {
		t.Errorf("attempt update count = %d, want 2 (once per call)", len(fe.updates))
	}
}

func TestExecute_GaveUp_SkipsPRPostsComment(t *testing.T) {
	ft, fe, fp, _, uc := seed()
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusGaveUp)))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.PRs) != 0 {
		t.Errorf("PRs should be empty on GaveUp, got %+v", resp.PRs)
	}
	if len(fp.creates) != 0 {
		t.Errorf("CreatePR must not be called on GaveUp: %+v", fp.creates)
	}
	if len(fe.updates) != 0 {
		t.Errorf("execution Update must not be called on GaveUp: %+v", fe.updates)
	}
	if ft.createMsgs != 1 {
		t.Errorf("tracker comment must still be posted on GaveUp, got %d", ft.createMsgs)
	}
}

func TestExecute_Failed_PostsCommentNoPR(t *testing.T) {
	ft, _, fp, _, uc := seed()
	if _, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusFailed))); err != nil {
		t.Fatal(err)
	}
	if len(fp.creates) != 0 {
		t.Error("CreatePR called on Failed")
	}
	if ft.createMsgs != 1 {
		t.Errorf("expected one comment on Failed, got %d", ft.createMsgs)
	}
}

func TestExecute_TrackerCommentIdempotent(t *testing.T) {
	ft, _, _, _, uc := seed()
	att := makeAttempt(ticketexecution.StatusGaveUp)
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.createMsgs != 1 {
		t.Errorf("duplicate publish must not duplicate tracker comment, got %d", ft.createMsgs)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	ft, _, _, _, uc := seed()
	ft.t = nil
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsMissingIDs(t *testing.T) {
	_, _, _, _, uc := seed()
	att := makeAttempt(ticketexecution.StatusSucceeded)
	att.ID = ""
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err == nil {
		t.Fatal("expected error for empty attempt ID")
	}
}

func TestExecute_CreatePRError_Propagates(t *testing.T) {
	_, _, fp, _, uc := seed()
	fp.createErr = errors.New("boom")
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RegistryError_Propagates(t *testing.T) {
	_, _, _, fr, uc := seed()
	fr.err = errors.New("registry down")
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected error")
	}
}

// multiRegistry routes each installationID to its own provider — used in
// bail-fast tests where repos need independent error configurations.
type multiRegistry struct {
	mu        sync.Mutex
	providers map[string]output.VCSProvider
	asked     []string
}

func (r *multiRegistry) ForInstallation(_ context.Context, id string) (output.VCSProvider, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, id)
	p, ok := r.providers[id]
	if !ok {
		return nil, fmt.Errorf("unknown installation: %s", id)
	}
	return p, nil
}

// TestExecute_ThreeOutcomes_BailFastOnProviderError documents the bail-fast
// policy: when repo B's CreatePR returns a ProviderError, publish returns
// immediately. Repo A's PR was already opened and recorded; repo C is never
// attempted.
func TestExecute_ThreeOutcomes_BailFastOnProviderError(t *testing.T) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", Name: "Add feature"}}
	fe := &fakeExecutions{}
	provA := &fakeProvider{prNumber: 11, prURL: "https://github.com/acme/repo-a/pull/11"}
	provB := &fakeProvider{createErr: &output.ProviderError{Err: errors.New("rate limited")}}
	provC := &fakeProvider{prNumber: 33, prURL: "https://github.com/acme/repo-c/pull/33"}
	reg := &multiRegistry{providers: map[string]output.VCSProvider{
		"inst-a": provA, "inst-b": provB, "inst-c": provC,
	}}
	uc := NewUseCase(ft, fe, reg, nil)

	outA := ticketexecution.WorkspaceOutcome{ID: "ow-a", AttemptID: "att-1", RepositoryID: "repo-a",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "aaa", HeadSHA: "bbb"}
	outB := ticketexecution.WorkspaceOutcome{ID: "ow-b", AttemptID: "att-1", RepositoryID: "repo-b",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "ccc", HeadSHA: "ddd"}
	outC := ticketexecution.WorkspaceOutcome{ID: "ow-c", AttemptID: "att-1", RepositoryID: "repo-c",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "eee", HeadSHA: "fff"}

	att := makeAttempt(ticketexecution.StatusSucceeded)
	cmd := Command{JobID: "job-X", Result: processexecution.Result{
		Attempt:  att,
		Outcomes: []ticketexecution.WorkspaceOutcome{outA, outB, outC},
		PublishRoutes: []processexecution.WorkspacePublishRoute{
			{RepoKey: "acme/repo-a", BaseBranch: "main", InstallationID: "inst-a"},
			{RepoKey: "acme/repo-b", BaseBranch: "main", InstallationID: "inst-b"},
			{RepoKey: "acme/repo-c", BaseBranch: "main", InstallationID: "inst-c"},
		},
		FinalMessage: "all good",
	}}

	_, err := uc.Execute(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected ProviderError, got nil")
	}
	if !output.IsProviderError(err) {
		t.Errorf("error = %v, want ProviderError", err)
	}
	// Repo A's PR was opened and its outcome updated.
	if len(provA.creates) != 1 {
		t.Errorf("repo-a CreatePR calls = %d, want 1", len(provA.creates))
	}
	if len(fe.updates) != 1 || fe.updates[0].OutcomeID != "ow-a" || fe.updates[0].PRNumber != 11 {
		t.Errorf("repo-a outcome update: %+v", fe.updates)
	}
	// Repo C was never attempted (bail-fast after B's error).
	if len(provC.creates) != 0 {
		t.Errorf("repo-c CreatePR calls = %d, want 0 (bail-fast)", len(provC.creates))
	}
}

// TestExecute_NoDeltaOutcomes_NoPRsOpened verifies that outcomes where
// BaseSHA == HeadSHA are skipped entirely — no provider calls, no outcome
// updates, success.
func TestExecute_NoDeltaOutcomes_NoPRsOpened(t *testing.T) {
	_, fe, fp, _, uc := seed()

	out1 := ticketexecution.WorkspaceOutcome{ID: "ow-1", AttemptID: "att-1", RepositoryID: "r1",
		BaseSHA: "abc", HeadSHA: "abc"}
	out2 := ticketexecution.WorkspaceOutcome{ID: "ow-2", AttemptID: "att-1", RepositoryID: "r2",
		BaseSHA: "def", HeadSHA: "def"}
	out3 := ticketexecution.WorkspaceOutcome{ID: "ow-3", AttemptID: "att-1", RepositoryID: "r3",
		BaseSHA: "ghi", HeadSHA: "ghi"}

	att := makeAttempt(ticketexecution.StatusSucceeded)
	cmd := makeCmdWithOutcomes(att, []ticketexecution.WorkspaceOutcome{out1, out2, out3})

	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.PRs) != 0 {
		t.Errorf("PRs = %d, want 0 (no delta)", len(resp.PRs))
	}
	if len(fp.creates) != 0 {
		t.Errorf("CreatePR called %d times, want 0", len(fp.creates))
	}
	if len(fe.updates) != 0 {
		t.Errorf("UpdateWorkspaceOutcomePR called %d times, want 0", len(fe.updates))
	}
}
