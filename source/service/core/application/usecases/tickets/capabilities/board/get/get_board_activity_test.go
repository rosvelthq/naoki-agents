package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

// fakeThreads answers LastActivityByTickets from a fixed map and records calls.
type fakeThreads struct {
	latest map[string]time.Time
	err    error
	calls  [][]string
	orgs   []string
}

func (f *fakeThreads) CountNonSystemByTicket(context.Context, string, string) (int64, error) {
	return 0, nil
}

func (f *fakeThreads) LastActivityByTickets(_ context.Context, orgID string, ids []string) (map[string]time.Time, error) {
	f.calls = append(f.calls, ids)
	f.orgs = append(f.orgs, orgID)
	if f.err != nil {
		return nil, f.err
	}
	return f.latest, nil
}

// activityBoard is a one-project board whose tickets were last updated at `updated`.
func activityBoard(threads *fakeThreads, updated time.Time, ids ...string) *getboard.UseCase {
	projects := &testutil.MockProjectRepository{
		ListFn: func(context.Context, int, int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}}, 1, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{{ID: "trk", ProjectID: projectID, Integration: tickettracker.IntegrationInternal}}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, trackerID string, _, _ int) ([]ticket.Ticket, int, error) {
			out := make([]ticket.Ticket, len(ids))
			for i, id := range ids {
				out[i] = ticket.Ticket{ID: id, OrganizationID: "org-1", TicketTrackerID: trackerID, Name: id, UpdatedAt: updated}
			}
			return out, len(out), nil
		},
		ListLabelsFn:    func(context.Context, string, int, int) ([]ticket.Label, int, error) { return nil, 0, nil },
		ListRelationsFn: func(context.Context, string, int, int) ([]ticket.Relation, int, error) { return nil, 0, nil },
	}
	prjMembers := &testutil.MockProjectMemberRepository{
		ListFn: func(context.Context, string) ([]project.Member, error) { return nil, nil },
	}
	return getboard.NewUseCase(projects, trackers, tickets, &testutil.MockTicketMemberRepository{}, prjMembers,
		&testutil.MockProjectRoleRepository{}, &testutil.MockPermissionEnforcer{}, threads)
}

func TestExecute_LastActivity(t *testing.T) {
	updated := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	newer := updated.Add(5 * time.Hour)
	older := updated.Add(-5 * time.Hour)

	cases := []struct {
		name    string
		threads *fakeThreads
		want    map[string]time.Time
	}{
		{
			name:    "a newer message wins over the ticket update; an older one does not",
			threads: &fakeThreads{latest: map[string]time.Time{"t-1": newer, "t-2": older}},
			want:    map[string]time.Time{"t-1": newer, "t-2": updated, "t-3": updated},
		},
		{
			name:    "a failed lookup falls back to UpdatedAt and the board still answers",
			threads: &fakeThreads{err: errors.New("db down")},
			want:    map[string]time.Time{"t-1": updated, "t-2": updated, "t-3": updated},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc := activityBoard(tc.threads, updated, "t-1", "t-2", "t-3")
			resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1"})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, bt := range resp.Tickets {
				if !bt.UpdatedAt.Equal(updated) {
					t.Errorf("%s UpdatedAt = %v, want %v", bt.ID, bt.UpdatedAt, updated)
				}
				if !bt.LastActivityAt.Equal(tc.want[bt.ID]) {
					t.Errorf("%s LastActivityAt = %v, want %v", bt.ID, bt.LastActivityAt, tc.want[bt.ID])
				}
			}
			if len(tc.threads.calls) != 1 || len(tc.threads.calls[0]) != 3 || tc.threads.orgs[0] != "org-1" {
				t.Errorf("lookups = %v (orgs %v), want one call for org-1 with the 3 tickets", tc.threads.calls, tc.threads.orgs)
			}
		})
	}
}
