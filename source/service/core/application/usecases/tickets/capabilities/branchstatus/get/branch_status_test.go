package get

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type statusTickets struct {
	output.TicketRepository
	ticket *ticket.Ticket
}

func (f statusTickets) GetByID(context.Context, string) (*ticket.Ticket, error) { return f.ticket, nil }

type statusEvents struct {
	output.TicketEventRepository
	refs []execpayload.PullRequestRef
}

func (f statusEvents) ListByTicket(_ context.Context, _ string, offset, _ int) ([]ticketevent.Event, int, error) {
	if offset != 0 {
		return nil, 1, nil
	}
	payload, _ := json.Marshal(execpayload.Payload{PullRequests: f.refs})
	return []ticketevent.Event{{ID: "event-1", Kind: ticketevent.KindExecuted, Payload: payload}}, 1, nil
}

type statusProvider struct {
	output.VCSProvider
	pr         *vcs.PullRequest
	getErr     error
	ahead      int
	behind     int
	compareErr error
}

func (p statusProvider) GetPR(context.Context, string, string, int) (*vcs.PullRequest, error) {
	return p.pr, p.getErr
}

func (p statusProvider) CompareBranches(context.Context, string, string, string, string) (int, int, error) {
	return p.ahead, p.behind, p.compareErr
}

type statusRegistry struct{ providers map[string]output.VCSProvider }

func (r statusRegistry) ForInstallation(_ context.Context, id string) (output.VCSProvider, error) {
	p, ok := r.providers[id]
	if !ok {
		return nil, errors.New("provider unavailable")
	}
	return p, nil
}

type statusTrackers struct {
	output.TicketTrackerRepository
	tracker *tickettracker.TicketTracker
}

func (f statusTrackers) GetByID(context.Context, string) (*tickettracker.TicketTracker, error) {
	return f.tracker, nil
}

type statusLinks struct {
	output.VCSRepositoryLinkRepository
}
type statusInstallations struct {
	output.VCSInstallationRepository
}

func statusUseCase(refs []execpayload.PullRequestRef, providers map[string]output.VCSProvider) *UseCase {
	return NewUseCase(
		statusTickets{ticket: &ticket.Ticket{ID: "ticket-1", TicketTrackerID: "tracker-1"}},
		statusEvents{refs: refs},
		statusRegistry{providers: providers},
		statusTrackers{},
		statusLinks{},
		statusInstallations{},
	)
}

func TestExecute_ReportsConflict(t *testing.T) {
	uc := statusUseCase([]execpayload.PullRequestRef{{RepoKey: "acme/app", Number: 12, InstallationID: "install-1"}}, map[string]output.VCSProvider{
		"install-1": statusProvider{pr: &vcs.PullRequest{Number: 12, State: vcs.PRStateOpen, BaseBranch: "main", HeadBranch: "naoki/exec/ticket-1/1", MergeableState: vcs.PRMergeableStateDirty}, ahead: 5, behind: 3},
	})

	got, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Repos) != 1 || !got.Repos[0].Conflict || got.Repos[0].Behind != 3 || got.Repos[0].Ahead != 5 || got.Repos[0].PullRequestNumber != 12 {
		t.Fatalf("response = %+v", got)
	}
}

func TestExecute_ReportsBehindWithoutConflict(t *testing.T) {
	uc := statusUseCase([]execpayload.PullRequestRef{{RepoKey: "acme/app", Number: 12, InstallationID: "install-1"}}, map[string]output.VCSProvider{
		"install-1": statusProvider{pr: &vcs.PullRequest{Number: 12, State: vcs.PRStateOpen, BaseBranch: "main", HeadBranch: "naoki/exec/ticket-1/1"}, behind: 2},
	})

	got, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Repos) != 1 || got.Repos[0].Conflict || got.Repos[0].Behind != 2 {
		t.Fatalf("response = %+v", got)
	}
}

func TestExecute_NoOpenPullRequestReturnsEmptyArray(t *testing.T) {
	uc := statusUseCase(nil, nil)

	got, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Repos == nil || len(got.Repos) != 0 {
		t.Fatalf("repos = %#v, want empty non-nil array", got.Repos)
	}
}

func TestExecute_OmitsOnlyRepositoryWhoseProviderErrors(t *testing.T) {
	uc := statusUseCase([]execpayload.PullRequestRef{
		{RepoKey: "acme/broken", Number: 10, InstallationID: "broken"},
		{RepoKey: "acme/app", Number: 12, InstallationID: "healthy"},
	}, map[string]output.VCSProvider{
		"broken":  statusProvider{getErr: errors.New("github unavailable")},
		"healthy": statusProvider{pr: &vcs.PullRequest{Number: 12, State: vcs.PRStateOpen, BaseBranch: "main", HeadBranch: "naoki/exec/ticket-1/1"}},
	})

	got, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Repos) != 1 || got.Repos[0].RepoKey != "acme/app" {
		t.Fatalf("response = %+v", got)
	}
}
