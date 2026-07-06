package publishticket

import (
	"context"
	"errors"
	"testing"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// --- fakes (embed interfaces so only the used methods are implemented) ---

type fakeTickets struct {
	output.TicketRepository
	t *ticket.Ticket
}

func (f *fakeTickets) GetByID(context.Context, string) (*ticket.Ticket, error) { return f.t, nil }

type fakePRRepo struct {
	prs    []ticket.PullRequest
	states map[int]ticket.PullRequestState
}

func (r *fakePRRepo) Save(context.Context, ticket.PullRequest) error { return nil }
func (r *fakePRRepo) ListByTicketID(context.Context, string) ([]ticket.PullRequest, error) {
	return r.prs, nil
}
func (r *fakePRRepo) SetState(_ context.Context, _ string, _ string, prNumber int, state ticket.PullRequestState) error {
	if r.states == nil {
		r.states = map[int]ticket.PullRequestState{}
	}
	r.states[prNumber] = state
	return nil
}

type fakeProvider struct {
	output.VCSProvider
	merged   []int
	mergeErr error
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

func seed(prs []ticket.PullRequest, prov output.VCSProvider) (*fakePRRepo, *recordingMove, *UseCase) {
	repo := &fakePRRepo{prs: prs}
	move := &recordingMove{}
	uc := NewUseCase(
		&fakeTickets{t: &ticket.Ticket{ID: "t-1"}},
		repo,
		fakeRegistry{p: prov},
		move,
	)
	return repo, move, uc
}

func TestExecute_MergesOpenPRsAndMovesDone(t *testing.T) {
	prov := &fakeProvider{}
	repo, move, uc := seed([]ticket.PullRequest{
		{TicketID: "t-1", RepoFullName: "acme/repo", PRNumber: 7, InstallationID: "inst-1", State: ticket.PullRequestOpen},
	}, prov)

	resp, err := uc.Execute(context.Background(), Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.merged) != 1 || prov.merged[0] != 7 {
		t.Fatalf("merged = %v, want [7]", prov.merged)
	}
	if repo.states[7] != ticket.PullRequestMerged {
		t.Fatalf("pr 7 state = %q, want MERGED", repo.states[7])
	}
	if !resp.MovedToDone || len(move.moves) != 1 || move.moves[0].Status != ticket.StatusDone {
		t.Fatalf("expected move to DONE, got %+v", move.moves)
	}
}

func TestExecute_SkipsAlreadyMergedAndErrorsWhenNoneOpen(t *testing.T) {
	prov := &fakeProvider{}
	_, _, uc := seed([]ticket.PullRequest{
		{TicketID: "t-1", RepoFullName: "acme/repo", PRNumber: 7, State: ticket.PullRequestMerged},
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
	prov := &fakeProvider{mergeErr: errors.New("boom")}
	_, move, uc := seed([]ticket.PullRequest{
		{TicketID: "t-1", RepoFullName: "acme/repo", PRNumber: 7, State: ticket.PullRequestOpen},
	}, prov)

	if _, err := uc.Execute(context.Background(), Command{TicketID: "t-1"}); err == nil {
		t.Fatal("expected merge error")
	}
	if len(move.moves) != 0 {
		t.Fatalf("ticket must not move to DONE on merge failure, got %+v", move.moves)
	}
}
