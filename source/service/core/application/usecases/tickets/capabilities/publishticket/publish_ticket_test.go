package publishticket

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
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
	state    vcs.PRState
	merged   []int
	mergeErr error
}

func (p *fakeProvider) GetPR(_ context.Context, _, _ string, prNumber int) (*vcs.PullRequest, error) {
	st := p.state
	if st == "" {
		st = vcs.PRStateOpen
	}
	return &vcs.PullRequest{Number: prNumber, State: st}, nil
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

func seed(prs []execpayload.PullRequestRef, prov output.VCSProvider) (*recordingMove, *UseCase) {
	move := &recordingMove{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1"}},
		&fakeEvents{prs: prs},
		fakeRegistry{p: prov},
		move,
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

func TestExecute_SkipsAlreadyMergedAndErrorsWhenNoneOpen(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateMerged}
	_, uc := seed([]execpayload.PullRequestRef{
		{RepoKey: "acme/repo", Number: 7, InstallationID: "inst-1"},
	}, prov)

	_, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err == nil {
		t.Fatal("expected error when no open PR to publish")
	}
	if len(prov.merged) != 0 {
		t.Fatalf("merged = %v, want none", prov.merged)
	}
}

func TestExecute_MergeErrorPropagatesNoMove(t *testing.T) {
	prov := &fakeProvider{state: vcs.PRStateOpen, mergeErr: errors.New("boom")}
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
