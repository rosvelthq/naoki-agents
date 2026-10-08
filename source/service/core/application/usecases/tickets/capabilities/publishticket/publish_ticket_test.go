package publishticket

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/execbranch"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// --- fakes (embed interfaces so only the used methods are implemented) ---

type fakeTickets struct {
	output.TicketRepository
	t *ticket.Ticket
}

func (f *fakeTickets) GetByID(context.Context, string) (*ticket.Ticket, error) { return f.t, nil }

// fakeEvents returns a single EXECUTED event whose payload carries the given
// PRs — mirroring what an EXECUTION publish records in tkt_events.
type fakeEvents struct {
	output.TicketEventRepository
	prs []execpayload.PullRequestRef
}

func (f *fakeEvents) ListByTicket(_ context.Context, _ string, offset, _ int) ([]ticketevent.Event, int, error) {
	if offset > 0 {
		return nil, 1, nil
	}
	raw, _ := json.Marshal(execpayload.Payload{AttemptID: "a-1", PullRequests: f.prs})
	return []ticketevent.Event{{
		ID:       "e-1",
		TicketID: "t-1",
		Kind:     ticketevent.KindExecuted,
		Payload:  raw,
	}}, 1, nil
}

type fakeProvider struct {
	output.VCSProvider
	state          vcs.PRState
	mergeableState string
	states         map[int]vcs.PRState
	merged         []int
	mergeErr       error
	openPRs        []vcs.PullRequest // returned by ListOpenPullRequests (branch discovery)
}

func (p *fakeProvider) GetPR(_ context.Context, _, _ string, prNumber int) (*vcs.PullRequest, error) {
	st := p.state
	if p.states != nil {
		if state, ok := p.states[prNumber]; ok {
			st = state
		}
	}
	if st == "" {
		st = vcs.PRStateOpen
	}
	return &vcs.PullRequest{Number: prNumber, State: st, MergeableState: p.mergeableState}, nil
}

func (p *fakeProvider) ListOpenPullRequests(context.Context, string, string, output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	return p.openPRs, nil
}

func (p *fakeProvider) MergePR(_ context.Context, _, _ string, prNumber int, _ vcs.MergeMethod) error {
	if p.mergeErr != nil {
		return p.mergeErr
	}
	p.merged = append(p.merged, prNumber)
	return nil
}

type fakeRegistry struct{ p output.VCSProvider }

func (r fakeRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return r.p, nil
}

type recordingMove struct{ moves []ticket.MoveCommand }

func (m *recordingMove) Move(_ context.Context, _ string, cmd ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	m.moves = append(m.moves, cmd)
	return &ticketmove.MoveResult{}, nil
}

// Live-discovery deps: only exercised when the event log yields no PRs. Embed
// the interfaces so unused methods stay nil; the fields feed the fallback test.
type fakeTrackers struct {
	output.TicketTrackerRepository
	tracker *tickettracker.TicketTracker
}

func (f *fakeTrackers) GetByID(context.Context, string) (*tickettracker.TicketTracker, error) {
	return f.tracker, nil
}

type fakeLinks struct {
	output.VCSRepositoryLinkRepository
	rows []vcs.RepositoryLinkWithRepo
}

func (f *fakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return f.rows, nil
}

type fakeInstallations struct {
	output.VCSInstallationRepository
}

type fakeActionRunRepo struct {
	output.ActionRunRepository
	created []actionrun.Run
}

func (f *fakeActionRunRepo) GetByOccurrence(context.Context, string, actionrun.ActionKind, string) (*actionrun.Run, error) {
	return nil, nil
}

func (f *fakeActionRunRepo) Create(_ context.Context, run actionrun.Run) (*actionrun.Run, error) {
	run.ID = "run-1"
	f.created = append(f.created, run)
	return &run, nil
}

func (f *fakeActionRunRepo) Update(context.Context, actionrun.Run) error { return nil }

type fakeDispatch struct {
	calls        int
	publishAfter bool
}

func (d *fakeDispatch) Enqueue(_ context.Context, requests ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	d.calls += len(requests)
	out := make([]job.Job, 0, len(requests))
	for _, r := range requests {
		if raw, err := r.PayloadBytes(); err == nil {
			var p struct {
				PublishAfter bool `json:"publish_after"`
			}
			_ = json.Unmarshal(raw, &p)
			if p.PublishAfter {
				d.publishAfter = true
			}
		}
		out = append(out, job.Job{ID: "job-1", Kind: r.Kind()})
	}
	return out, nil
}

func seed(prs []execpayload.PullRequestRef, prov output.VCSProvider) (*recordingMove, *UseCase) {
	move := &recordingMove{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tr-1"}},
		&fakeEvents{prs: prs},
		fakeRegistry{p: prov},
		move,
		&fakeTrackers{tracker: &tickettracker.TicketTracker{
			ID:             "tr-1",
			OrganizationID: "org-1",
			ProjectID:      "proj-1",
		}},
		&fakeLinks{},
		&fakeInstallations{},
	)
	return move, uc
}

func TestExecute_MergesOpenPRsAndMovesDone(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 || prov.merged[0] != 7 {
		t.Fatalf("merged = %v, want [7]", prov.merged)
	}
	if len(resp.MergedPRs) != 1 || resp.MergedPRs[0] != 7 {
		t.Fatalf("resp.MergedPRs = %v, want [7]", resp.MergedPRs)
	}
	if !resp.MovedToDone || len(move.moves) != 1 || move.moves[0].Status != ticket.StatusDone {
		t.Fatalf("expected move to DONE, got %+v", move.moves)
	}
}

func TestExecute_AlreadyMergedClosesTheTicket(t *testing.T) {
	// A publish merged and then failed to close the ticket: the retry finds
	// nothing open and finishes the job instead of failing again.
	prov := &fakeProvider{state: vcs.PRStateMerged}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 0 {
		t.Fatalf("merged = %v, want none (already merged)", prov.merged)
	}
	if !resp.MovedToDone || len(move.moves) != 1 || move.moves[0].Status != ticket.StatusDone {
		t.Fatalf("expected the ticket closed, got %+v", move.moves)
	}
}

func TestExecute_NothingOpenNothingMergedErrors(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateClosed}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); !errors.Is(err, ErrNoOpenPullRequest) {
		t.Fatalf("err = %v, want ErrNoOpenPullRequest", err)
	}
	if len(move.moves) != 0 {
		t.Fatalf("must not move, got %+v", move.moves)
	}
}

func TestExecute_DraftPullRequestDoesNotMoveTicket(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateDraft}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	_, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if !errors.Is(err, ErrPullRequestDraft) {
		t.Fatalf("err = %v, want ErrPullRequestDraft", err)
	}
	if len(prov.merged) != 0 {
		t.Fatalf("merged = %v, want none", prov.merged)
	}
	if len(move.moves) != 0 {
		t.Fatalf("must not move, got %+v", move.moves)
	}
}

func TestExecute_ConflictedPullRequestDoesNotMergeOrEnqueueSync(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen, mergeableState: vcs.PRMergeableStateDirty}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)
	dispatch := &fakeDispatch{}
	uc = uc.WithDispatch(dispatch)

	_, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if !errors.Is(err, ErrPullRequestConflict) {
		t.Fatalf("err = %v, want ErrPullRequestConflict", err)
	}
	if len(prov.merged) != 0 {
		t.Fatalf("merged = %v, want none", prov.merged)
	}
	if dispatch.calls != 0 {
		t.Fatalf("sync should not be enqueued, calls=%d", dispatch.calls)
	}
	if len(move.moves) != 0 {
		t.Fatalf("must not move, got %+v", move.moves)
	}
}

func TestExecute_PublishClosesFromBacklog(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)
	uc.tickets.(*fakeTickets).t.Status = ticket.StatusBacklog

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(move.moves) != 1 || !move.moves[0].AllowAnyTransition {
		t.Fatalf("publish must close the ticket from BACKLOG, got %+v", move.moves)
	}
}

func TestExecute_NotMergedErrorPropagatesNoMove(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen, mergeErr: &vcs.PullRequestNotMergedError{Message: "required status checks must pass"}}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err == nil {
		t.Fatal("expected merge error")
	}
	if len(move.moves) != 0 {
		t.Fatalf("ticket must not move to DONE on merge failure, got %+v", move.moves)
	}
}

func TestExecute_MergeBlocked_EnqueuesSyncThenPublish(t *testing.T) {
	prov := &fakeProvider{
		state:    vcs.PRStateOpen,
		mergeErr: errors.New("merge PR #7: 405 Method Not Allowed []"),
	}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)
	dispatch := &fakeDispatch{}
	uc = uc.WithDispatch(dispatch)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("expected sync queued, got err: %v", err)
	}
	if !resp.SyncQueued || resp.SyncJobID == "" {
		t.Fatalf("want SyncQueued, got %+v", resp)
	}
	if dispatch.calls != 1 {
		t.Fatalf("dispatch calls = %d, want 1", dispatch.calls)
	}
	if !dispatch.publishAfter {
		t.Fatal("enqueued job must set publish_after")
	}
	if len(move.moves) != 0 {
		t.Fatalf("must not move to DONE while syncing, got %+v", move.moves)
	}
	if len(prov.merged) != 0 {
		t.Fatalf("must not record merge, got %v", prov.merged)
	}
}

func TestExecute_MergeBlocked_SkipAutoSyncPropagates(t *testing.T) {
	prov := &fakeProvider{
		state:    vcs.PRStateOpen,
		mergeErr: errors.New("pull request is not mergeable"),
	}
	move, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)
	dispatch := &fakeDispatch{}
	uc = uc.WithDispatch(dispatch)

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1", SkipAutoSync: true}); err == nil {
		t.Fatal("expected merge error when SkipAutoSync")
	}
	if dispatch.calls != 0 {
		t.Fatalf("must not re-enqueue sync, calls=%d", dispatch.calls)
	}
	if len(move.moves) != 0 {
		t.Fatalf("must not move, got %+v", move.moves)
	}
}

// A session records no EXECUTED event, so the log yields no PRs. Publish must
// still find and merge the ticket's open PR by its deterministic branch.
func TestExecute_DiscoversPRByBranchWhenNoEvents(t *testing.T) {
	branch := execbranch.Name("t-1")
	prov := &fakeProvider{
		state:   vcs.PRStateOpen,
		openPRs: []vcs.PullRequest{{Number: 42, HeadBranch: branch, State: vcs.PRStateOpen}},
	}
	move := &recordingMove{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "trk-1"}},
		&fakeEvents{prs: nil}, // no PRs in the event log -> fallback to live discovery
		fakeRegistry{p: prov},
		move,
		&fakeTrackers{tracker: &tickettracker.TicketTracker{ProjectID: "proj-1"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{
			{Repository: vcs.Repository{FullName: "acme/repo", InstallationRID: "inst-1"}},
		}},
		&fakeInstallations{},
	)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 || prov.merged[0] != 42 {
		t.Fatalf("merged = %v, want [42]", prov.merged)
	}
	if !resp.MovedToDone {
		t.Fatalf("expected move to DONE, got %+v", move.moves)
	}
}

func TestExecute_DiscoversOpenPRWhenRecordedReferencesAreClosed(t *testing.T) {
	branch := execbranch.Name("t-1")
	prov := &fakeProvider{
		states:  map[int]vcs.PRState{7: vcs.PRStateClosed, 42: vcs.PRStateOpen},
		openPRs: []vcs.PullRequest{{Number: 42, HeadBranch: branch, State: vcs.PRStateOpen}},
	}
	move := &recordingMove{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "trk-1"}},
		&fakeEvents{prs: []execpayload.PullRequestRef{{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"}}},
		fakeRegistry{p: prov},
		move,
		&fakeTrackers{tracker: &tickettracker.TicketTracker{ProjectID: "proj-1"}},
		&fakeLinks{rows: []vcs.RepositoryLinkWithRepo{
			{Repository: vcs.Repository{FullName: "acme/repo", InstallationRID: "inst-1"}},
		}},
		&fakeInstallations{},
	)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 || prov.merged[0] != 42 {
		t.Fatalf("merged = %v, want [42]", prov.merged)
	}
	if len(resp.MergedPRs) != 1 || resp.MergedPRs[0] != 42 || !resp.MovedToDone {
		t.Fatalf("response = %+v", resp)
	}
	if len(move.moves) != 1 {
		t.Fatalf("moves = %+v", move.moves)
	}
}

// Interactive sessions can't use the standard pipeline move (ticketMove rejects
// them), so publish merges + enqueues Actions but must NOT call Move.
func TestExecute_InteractiveMergesButSkipsPipelineMove(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen}
	move := &recordingMove{}
	dispatch := &fakeDispatch{}
	runs := &fakeActionRunRepo{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1", Kind: ticket.KindInteractive, TicketTrackerID: "tr-1"}},
		&fakeEvents{prs: []execpayload.PullRequestRef{{RepoKey: "acme/repo", Number: 9, InstallationID: "inst-1"}}},
		fakeRegistry{p: prov},
		move,
		&fakeTrackers{tracker: &tickettracker.TicketTracker{
			ID:             "tr-1",
			OrganizationID: "org-1",
			ProjectID:      "proj-1",
		}},
		&fakeLinks{},
		&fakeInstallations{},
	).WithActionRuns(runs, nil, dispatch)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 || prov.merged[0] != 9 {
		t.Fatalf("merged = %v, want [9]", prov.merged)
	}
	if resp.MovedToDone {
		t.Fatal("interactive publish must not move via the pipeline")
	}
	if len(move.moves) != 0 {
		t.Fatalf("ticketMove.Move must not run for interactive, got %+v", move.moves)
	}
	if resp.EnqueuedActionRunJobID == "" || dispatch.calls == 0 {
		t.Fatalf("interactive merge must enqueue action, job=%q calls=%d", resp.EnqueuedActionRunJobID, dispatch.calls)
	}
}

func TestExecute_DedupesPRsAcrossEvents(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen}
	// Same PR referenced twice (e.g. re-published) must merge once.
	_, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 {
		t.Fatalf("merged = %v, want a single merge", prov.merged)
	}
}
