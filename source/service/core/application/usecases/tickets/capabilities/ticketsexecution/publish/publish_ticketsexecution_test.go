package publish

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
	"naokiagents/service/core/application/library/gitensure"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/jobdispatch"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	codereviewpayload "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/payload"
	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/tickettracker"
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
func (f *fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (f *fakeTickets) CreateMessage(_ context.Context, m ticket.Message) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createMsgs++
	if f.messages == nil {
		f.messages = map[string][]ticket.Message{}
	}
	m.ID = "msg-new"
	f.messages[m.ThreadID] = append(f.messages[m.ThreadID], m)
	return m.ID, time.Time{}, nil
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { panic("unused") }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { panic("unused") }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { panic("unused") }

// Unused TicketRepository methods.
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
	openPRs   []vcs.PullRequest
	behindBy  int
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
func (p *fakeProvider) CompareBranches(context.Context, string, string, string, string) (int, int, error) {
	return 0, p.behindBy, nil
}
func (*fakeProvider) GetLatestCommit(context.Context, string, string, string) (*vcs.Commit, error) {
	panic("unused")
}
func (*fakeProvider) MergePR(context.Context, string, string, int, vcs.MergeMethod) error {
	panic("unused")
}
func (*fakeProvider) ClosePR(context.Context, string, string, int) error { panic("unused") }
func (p *fakeProvider) ListOpenPullRequests(_ context.Context, _, _ string, opts output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.openPRs) == 0 {
		return nil, nil
	}
	prefix := opts.HeadBranchPrefix
	var out []vcs.PullRequest
	for _, pr := range p.openPRs {
		if prefix != "" && !strings.HasPrefix(pr.HeadBranch, prefix) {
			continue
		}
		out = append(out, pr)
	}
	return out, nil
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
func (*fakeProvider) ArchiveURLAt(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (*fakeProvider) CreateRepository(context.Context, string, vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	panic("unused")
}
func (*fakeProvider) GetPR(_ context.Context, _, _ string, _ int) (*vcs.PullRequest, error) {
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

type noopTicketMove struct{}

func (noopTicketMove) Move(context.Context, string, ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	return &ticketmove.MoveResult{}, nil
}

type recordingTicketMove struct {
	mu    sync.Mutex
	moves []ticket.MoveCommand
}

func (m *recordingTicketMove) Move(_ context.Context, _ string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.moves = append(m.moves, move)
	return &ticketmove.MoveResult{}, nil
}

type fakeQueue struct {
	mu       sync.Mutex
	enqueued []job.Job
}

func (f *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j.ID = fmt.Sprintf("cr-job-%d", len(f.enqueued)+1)
	f.enqueued = append(f.enqueued, j)
	return j, nil
}

func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (*fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (*fakeQueue) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeQueue) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeQueue) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeQueue) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*fakeQueue) TouchActivityBatch(context.Context, []string) error { return nil }

func seedWithQueue(ticketMove ticketmove.TicketMoveService) (*fakeTickets, *fakeProvider, *fakeRegistry, *fakeQueue, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Name: "Add feature"}}
	fp := &fakeProvider{prNumber: 7, prURL: "https://github.com/acme/repo/pull/7"}
	fr := &fakeRegistry{provider: fp}
	fq := &fakeQueue{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1", ProjectID: "proj-1"}, nil
		},
	}
	uc := NewUseCase(ft, trackers, fr, jobdispatch.New(fq, nil), broadcastutil.NoopBroadcast, ticketMove, nil)
	return ft, fp, fr, fq, uc
}

func seed() (*fakeTickets, *fakeProvider, *fakeRegistry, *UseCase) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", Name: "Add feature"}}
	fp := &fakeProvider{prNumber: 7, prURL: "https://github.com/acme/repo/pull/7"}
	fr := &fakeRegistry{provider: fp}
	uc := NewUseCase(ft, nil, fr, nil, broadcastutil.NoopBroadcast, noopTicketMove{}, nil)
	return ft, fp, fr, uc
}

type fakeActionRuns struct {
	mu    sync.Mutex
	seq   int
	byID  map[string]*actionrun.Run
	byOcc map[string]*actionrun.Run
}

func newFakeActionRuns() *fakeActionRuns {
	return &fakeActionRuns{
		byID:  map[string]*actionrun.Run{},
		byOcc: map[string]*actionrun.Run{},
	}
}

func occurrenceKey(ticketID string, kind actionrun.ActionKind, occurrence string) string {
	return ticketID + "|" + string(kind) + "|" + occurrence
}

func (f *fakeActionRuns) Create(_ context.Context, run actionrun.Run) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	cp := run
	cp.ID = fmt.Sprintf("run-%d", f.seq)
	f.byID[cp.ID] = &cp
	f.byOcc[occurrenceKey(cp.TicketID, cp.ActionKind, cp.OccurrenceKey)] = &cp
	out := cp
	return &out, nil
}

func (f *fakeActionRuns) GetByID(_ context.Context, id string) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.byID[id]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (f *fakeActionRuns) Update(_ context.Context, run actionrun.Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := run
	f.byID[run.ID] = &cp
	f.byOcc[occurrenceKey(cp.TicketID, cp.ActionKind, cp.OccurrenceKey)] = &cp
	return nil
}

func (f *fakeActionRuns) GetByOccurrence(_ context.Context, ticketID string, actionKind actionrun.ActionKind, occurrenceKeyVal string) (*actionrun.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.byOcc[occurrenceKey(ticketID, actionKind, occurrenceKeyVal)]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (f *fakeActionRuns) ListByProject(_ context.Context, projectID string, offset, limit int) ([]actionrun.Run, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []actionrun.Run
	for _, r := range f.byID {
		if r.ProjectID == projectID {
			all = append(all, *r)
		}
	}
	total := len(all)
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return all[offset:end], total, nil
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
	routes := make([]WorkspacePublishRoute, len(outcomes))
	for i := range outcomes {
		routes[i] = WorkspacePublishRoute{
			RepositoryID:   outcomes[i].RepositoryID,
			RepoKey:        "acme/repo",
			BaseBranch:     "main",
			InstallationID: "inst-1",
		}
	}
	return Command{
		JobID: "job-X", Attempt: att, Outcomes: outcomes,
		PublishRoutes: routes, FinalMessage: "all good",
	}
}

func TestExecute_Succeeded_OpensPRAndComments(t *testing.T) {
	ft, fp, fr, uc := seed()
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
	if !strings.Contains(cr.Body, publishlib.AttemptMarker("att-1")) {
		t.Errorf("PR body missing marker:\n%s", cr.Body)
	}
	if !strings.HasPrefix(cr.Title, "[naoki] ") {
		t.Errorf("title prefix: %q", cr.Title)
	}
	if ft.createMsgs != 0 {
		t.Errorf("CreateMessage calls = %d, want 0 (outcomes in tkt_events)", ft.createMsgs)
	}
	if len(fr.asked) != 2 || fr.asked[0] != "inst-1" || fr.asked[1] != "inst-1" {
		t.Errorf("registry calls = %+v (detect + open PR)", fr.asked)
	}
}

func TestExecute_BranchBehind_AutoEnqueuesSyncNoPR(t *testing.T) {
	ft, fp, fr, fq, uc := seedWithQueue(noopTicketMove{})
	fp.behindBy = 2
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected branch_behind error")
	}
	ge := gitensure.AsError(err)
	if ge == nil || ge.Code != gitensure.CodeBranchBehind {
		t.Fatalf("want branch_behind, got %v", err)
	}
	if ge.CTA != "" {
		t.Fatalf("CTA must be empty (platform auto-enqueues); got %q", ge.CTA)
	}
	if !strings.Contains(ge.Message, "GIT_SYNC_BASE enqueued") {
		t.Fatalf("message should note enqueue: %q", ge.Message)
	}
	if len(fp.creates) != 0 {
		t.Fatalf("CreatePR must not run when behind; got %d", len(fp.creates))
	}
	if len(fq.enqueued) != 1 || fq.enqueued[0].Kind != job.KindGitSyncBase {
		t.Fatalf("want one GIT_SYNC_BASE job, got %+v", fq.enqueued)
	}
	_ = ft
	_ = fr
}

func TestExecute_Idempotent_UpdatesExistingPR(t *testing.T) {
	ft, fp, _, uc := seed()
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
	if ft.createMsgs != 0 {
		t.Errorf("tracker comment must not be posted, got %d", ft.createMsgs)
	}
}

func TestExecute_ReusesExistingPRByHeadBranch(t *testing.T) {
	_, fp, _, uc := seed()
	fp.openPRs = []vcs.PullRequest{{
		Number:     11,
		HTMLURL:    "https://github.com/acme/repo/pull/11",
		HeadBranch: "naoki/exec/t-1/1",
	}}
	att := makeAttempt(ticketexecution.StatusSucceeded)
	resp, err := uc.Execute(context.Background(), makeCmd(att))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(fp.creates) != 0 {
		t.Errorf("CreatePR calls = %d, want 0 when PR already open", len(fp.creates))
	}
	if len(fp.updates) != 1 {
		t.Fatalf("UpdatePR calls = %d, want 1", len(fp.updates))
	}
	if len(resp.PRs) != 1 || resp.PRs[0].Number != 11 {
		t.Errorf("PRs = %+v, want Number=11", resp.PRs)
	}
}

// The PR is open whether or not its body could be rewritten.
func TestExecute_FailedUpdateStillReportsTheOpenPR(t *testing.T) {
	_, fp, _, uc := seed()
	fp.openPRs = []vcs.PullRequest{{Number: 11, HTMLURL: "https://github.com/acme/repo/pull/11", HeadBranch: "naoki/exec/t-1/1"}}
	fp.updateErr = errors.New("rate limited")
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if !output.IsProviderError(err) {
		t.Fatalf("error = %v, want ProviderError", err)
	}
	if len(resp.PRs) != 1 || resp.PRs[0].Number != 11 || resp.PRs[0].URL == "" {
		t.Fatalf("PRs = %+v, want #11 with its URL", resp.PRs)
	}
}

func TestExecute_GaveUp_SkipsPR(t *testing.T) {
	ft, fp, _, uc := seed()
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
	if ft.createMsgs != 0 {
		t.Errorf("CreateMessage calls = %d, want 0", ft.createMsgs)
	}
}

func TestExecute_Failed_NoPR(t *testing.T) {
	ft, fp, _, uc := seed()
	if _, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusFailed))); err != nil {
		t.Fatal(err)
	}
	if len(fp.creates) != 0 {
		t.Error("CreatePR called on Failed")
	}
	if ft.createMsgs != 0 {
		t.Errorf("expected no comment on Failed, got %d", ft.createMsgs)
	}
}

func TestExecute_NoTrackerCommentOnReplay(t *testing.T) {
	ft, _, _, uc := seed()
	att := makeAttempt(ticketexecution.StatusGaveUp)
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err != nil {
		t.Fatal(err)
	}
	if ft.createMsgs != 0 {
		t.Errorf("duplicate publish must not create messages, got %d", ft.createMsgs)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	ft, _, _, uc := seed()
	ft.t = nil
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsMissingIDs(t *testing.T) {
	_, _, _, uc := seed()
	att := makeAttempt(ticketexecution.StatusSucceeded)
	att.ID = ""
	if _, err := uc.Execute(context.Background(), makeCmd(att)); err == nil {
		t.Fatal("expected error for empty attempt ID")
	}
}

func TestExecute_CreatePRError_Propagates(t *testing.T) {
	_, fp, _, uc := seed()
	fp.createErr = errors.New("boom")
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RegistryError_Propagates(t *testing.T) {
	_, _, fr, uc := seed()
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
	provA := &fakeProvider{prNumber: 11, prURL: "https://github.com/acme/repo-a/pull/11"}
	provB := &fakeProvider{createErr: &output.ProviderError{Err: errors.New("rate limited")}}
	provC := &fakeProvider{prNumber: 33, prURL: "https://github.com/acme/repo-c/pull/33"}
	reg := &multiRegistry{providers: map[string]output.VCSProvider{
		"inst-a": provA, "inst-b": provB, "inst-c": provC,
	}}
	uc := NewUseCase(ft, nil, reg, nil, broadcastutil.NoopBroadcast, noopTicketMove{}, nil)

	outA := ticketexecution.WorkspaceOutcome{ID: "ow-a", AttemptID: "att-1", RepositoryID: "repo-a",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "aaa", HeadSHA: "bbb"}
	outB := ticketexecution.WorkspaceOutcome{ID: "ow-b", AttemptID: "att-1", RepositoryID: "repo-b",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "ccc", HeadSHA: "ddd"}
	outC := ticketexecution.WorkspaceOutcome{ID: "ow-c", AttemptID: "att-1", RepositoryID: "repo-c",
		BranchName: "naoki/exec/t-1/1", BaseSHA: "eee", HeadSHA: "fff"}

	att := makeAttempt(ticketexecution.StatusSucceeded)
	cmd := Command{
		JobID: "job-X", Attempt: att,
		Outcomes: []ticketexecution.WorkspaceOutcome{outA, outB, outC},
		PublishRoutes: []WorkspacePublishRoute{
			{RepositoryID: "repo-a", RepoKey: "acme/repo-a", BaseBranch: "main", InstallationID: "inst-a"},
			{RepositoryID: "repo-b", RepoKey: "acme/repo-b", BaseBranch: "main", InstallationID: "inst-b"},
			{RepositoryID: "repo-c", RepoKey: "acme/repo-c", BaseBranch: "main", InstallationID: "inst-c"},
		},
		FinalMessage: "all good",
	}

	resp, err := uc.Execute(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected ProviderError, got nil")
	}
	if !output.IsProviderError(err) {
		t.Errorf("error = %v, want ProviderError", err)
	}
	// The caller learns which PR is already open.
	if len(resp.PRs) != 1 || resp.PRs[0].RepoKey != "acme/repo-a" || resp.PRs[0].Number != 11 {
		t.Errorf("response PRs = %+v, want repo-a #11", resp.PRs)
	}
	// Repo A's PR was opened.
	if len(provA.creates) != 1 {
		t.Errorf("repo-a CreatePR calls = %d, want 1", len(provA.creates))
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
	_, fp, _, uc := seed()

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
}

func TestExecute_RequiresTicketMoveWhenCodeReviewEnqueued(t *testing.T) {
	_, _, _, _, uc := seedWithQueue(nil)
	_, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err == nil || !strings.Contains(err.Error(), "TicketMoveService is required") {
		t.Fatalf("err = %v, want ticketMove required when CODE_REVIEW enqueued", err)
	}
}

func TestExecute_GaveUp_AllowsNilTicketMove(t *testing.T) {
	ft, _, _, _ := seed()
	uc := NewUseCase(ft, nil, nil, nil, broadcastutil.NoopBroadcast, nil, nil)
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusGaveUp)))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.PRs) != 0 {
		t.Errorf("PRs = %+v, want none", resp.PRs)
	}
	if ft.createMsgs != 0 {
		t.Errorf("CreateMessage calls = %d, want 0", ft.createMsgs)
	}
}

func TestExecute_EnqueuesCodeReviewPerPR(t *testing.T) {
	_, _, _, fq, uc := seedWithQueue(&recordingTicketMove{})
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var crJob *job.Job
	for i := range fq.enqueued {
		if fq.enqueued[i].Kind == job.KindCodeReview {
			crJob = &fq.enqueued[i]
			break
		}
	}
	if crJob == nil {
		t.Fatalf("enqueued jobs = %d, want CODE_REVIEW among %+v", len(fq.enqueued), kindsOf(fq.enqueued))
	}
	if crJob.Idempotency != "org:org-1:attempt:att-1:code_review:pr:7" {
		t.Fatalf("idempotency = %q", crJob.Idempotency)
	}
	var payload codereviewpayload.Payload
	if err := json.Unmarshal(crJob.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.InstallationID != "inst-1" || payload.RepoFullName != "acme/repo" || payload.PRNumber != 7 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.TicketID != "t-1" || payload.AttemptID != "att-1" {
		t.Fatalf("ticket context = %+v", payload)
	}
	if len(resp.EnqueuedCodeReviewIDs) != 1 || resp.EnqueuedCodeReviewIDs[0] != crJob.ID {
		t.Fatalf("response job ids = %+v, want [%s]", resp.EnqueuedCodeReviewIDs, crJob.ID)
	}
}

func TestExecute_DoesNotEnqueueTicketActionRunOnPublish(t *testing.T) {
	// Actions enqueue on merge/accept (publishticket), not execution publish.
	_, _, _, fq, uc := seedWithQueue(&recordingTicketMove{})
	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for i := range fq.enqueued {
		if fq.enqueued[i].Kind == job.KindTicketActionRun {
			t.Fatalf("execution publish must not enqueue TICKET_ACTION_RUN; got %+v", fq.enqueued[i])
		}
	}
	if resp.EnqueuedActionRunJobID != "" {
		t.Fatalf("EnqueuedActionRunJobID = %q, want empty", resp.EnqueuedActionRunJobID)
	}
}

func kindsOf(jobs []job.Job) []job.Kind {
	out := make([]job.Kind, len(jobs))
	for i, j := range jobs {
		out[i] = j.Kind
	}
	return out
}

func TestExecute_MarksAgenticQueuedWhenCodeReviewEnqueued(t *testing.T) {
	move := &recordingTicketMove{}
	_, _, _, _, uc := seedWithQueue(move)
	if _, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded))); err != nil {
		t.Fatal(err)
	}
	if len(move.moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(move.moves))
	}
	if move.moves[0].Status != ticket.StatusInReview {
		t.Fatalf("status = %q, want IN_REVIEW", move.moves[0].Status)
	}
	if move.moves[0].Agentic == nil || *move.moves[0].Agentic != ticket.AgenticQueued {
		t.Fatalf("agentic = %v, want QUEUED", move.moves[0].Agentic)
	}
}

func TestExecute_CodeReviewDisabled_OpensPRMovesInReviewNoEnqueue(t *testing.T) {
	move := &recordingTicketMove{}
	_, fp, _, fq, uc := seedWithQueue(move)
	uc.WithCodeReviewEnabled(false)

	resp, err := uc.Execute(context.Background(), makeCmd(makeAttempt(ticketexecution.StatusSucceeded)))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if fp.prNumber == 0 {
		t.Fatal("expected PR to be opened")
	}
	if len(fq.enqueued) != 0 {
		t.Fatalf("enqueued jobs = %+v, want none (actions enqueue on merge)", kindsOf(fq.enqueued))
	}
	if len(resp.EnqueuedCodeReviewIDs) != 0 {
		t.Fatalf("code review ids = %+v, want none", resp.EnqueuedCodeReviewIDs)
	}
	if resp.EnqueuedActionRunJobID != "" {
		t.Fatalf("EnqueuedActionRunJobID = %q, want empty", resp.EnqueuedActionRunJobID)
	}
	if len(move.moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(move.moves))
	}
	if move.moves[0].Status != ticket.StatusInReview {
		t.Fatalf("status = %q, want IN_REVIEW", move.moves[0].Status)
	}
	if move.moves[0].Agentic != nil {
		t.Fatalf("agentic = %v, want nil (awaiting manual accept)", *move.moves[0].Agentic)
	}
}

type mockPublishDependencyAnalyzer struct {
	blocker *dependencyanalyzer.DetectedBlocker
}

func (m mockPublishDependencyAnalyzer) AnalyzeDependencies(context.Context, string) (dependencyanalyzer.AnalyzeResult, error) {
	return dependencyanalyzer.AnalyzeResult{}, nil
}
func (m mockPublishDependencyAnalyzer) ApplyBlocker(context.Context, string, dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockPublishDependencyAnalyzer) ApplySuggestions(context.Context, string, string, []dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockPublishDependencyAnalyzer) BeforeMoveToInProgress(context.Context, string) error {
	return nil
}
func (m mockPublishDependencyAnalyzer) WireOnStart(context.Context, string, string) error {
	return nil
}
func (m mockPublishDependencyAnalyzer) PreflightCheck(context.Context, string, string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}
func (m mockPublishDependencyAnalyzer) PostPublishCheck(_ context.Context, _, _ string, shipped []string) (*dependencyanalyzer.DetectedBlocker, error) {
	if len(shipped) == 0 {
		return nil, nil
	}
	return m.blocker, nil
}

func TestExecute_PostPublishBlock_KeepsPRSkipsCodeReview(t *testing.T) {
	ft := &fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1", Name: "Add feature"}}
	fp := &fakeProvider{prNumber: 7, prURL: "https://github.com/acme/repo/pull/7"}
	fr := &fakeRegistry{provider: fp}
	fq := &fakeQueue{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	deps := mockPublishDependencyAnalyzer{blocker: &dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "peer-1",
		Reason:          "file overlap 80%",
		Confidence:      0.9,
	}}
	uc := NewUseCase(ft, trackers, fr, jobdispatch.New(fq, nil), broadcastutil.NoopBroadcast, noopTicketMove{}, deps)

	cmd := makeCmd(makeAttempt(ticketexecution.StatusSucceeded))
	cmd.Outcomes[0].Diff = "+++ b/internal/conflict.go\n"

	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.PRs) != 1 {
		t.Fatalf("PRs = %+v, want one PR kept", resp.PRs)
	}
	if !resp.PostPublishBlocked {
		t.Fatal("expected PostPublishBlocked")
	}
	if len(resp.EnqueuedCodeReviewIDs) != 0 {
		t.Fatalf("code review jobs = %+v, want none", resp.EnqueuedCodeReviewIDs)
	}
	if len(fq.enqueued) != 0 {
		t.Fatalf("queue enqueued = %d, want 0", len(fq.enqueued))
	}
	if len(fp.updates) != 1 {
		t.Fatalf("UpdatePR calls = %d, want 1 dependency note", len(fp.updates))
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
