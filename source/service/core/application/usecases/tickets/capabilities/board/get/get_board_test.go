package get_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

func newBoardUseCase(
	projects *testutil.MockProjectRepository,
	trackers *testutil.MockTicketTrackerRepository,
	tickets *testutil.MockTicketRepository,
	members *testutil.MockTicketMemberRepository,
	prjMembers *testutil.MockProjectMemberRepository,
	perms *testutil.MockPermissionEnforcer,
) *getboard.UseCase {
	return getboard.NewUseCase(projects, trackers, tickets, members, prjMembers, &testutil.MockProjectRoleRepository{}, perms, &fakeThreads{})
}

func TestExecute_AggregatesTicketsAndMembers(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}}, 1, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "trk-ext", ProjectID: projectID, Integration: tickettracker.IntegrationGitHub},
				{ID: "trk-int", ProjectID: projectID, Alias: "ALP", Integration: tickettracker.IntegrationInternal},
			}, 2, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, trackerID string, _, _ int) ([]ticket.Ticket, int, error) {
			return []ticket.Ticket{
				{ID: "t-1", TicketTrackerID: trackerID, Name: "First", Status: ticket.StatusBacklog, Priority: 2},
			}, 1, nil
		},
		ListLabelsFn: func(_ context.Context, ticketID string, _, _ int) ([]ticket.Label, int, error) {
			return []ticket.Label{{TicketID: ticketID, Label: "bug"}}, 1, nil
		},
		ListRelationsFn: func(_ context.Context, ticketID string, _, _ int) ([]ticket.Relation, int, error) {
			return []ticket.Relation{
				{ID: "r-1", FromTicketID: ticketID, ToTicketID: "t-2", Type: ticket.RelationBlockedBy},
			}, 1, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"acc-1"}, nil
		},
	}
	prjMembers := &testutil.MockProjectMemberRepository{
		ListFn: func(_ context.Context, projectID string) ([]project.Member, error) {
			return []project.Member{{ProjectID: projectID, AccountID: "acc-1"}, {ProjectID: projectID, AccountID: "acc-2"}}, nil
		},
	}

	uc := newBoardUseCase(projects, trackers, tickets, members, prjMembers, &testutil.MockPermissionEnforcer{})
	resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(resp.Tickets) != 1 {
		t.Fatalf("Tickets len = %d, want 1", len(resp.Tickets))
	}
	got := resp.Tickets[0]
	if got.TrackerID != "trk-int" {
		t.Errorf("TrackerID = %q, want trk-int (internal tracker)", got.TrackerID)
	}
	if got.ProjectID != "p-1" || got.ProjectName != "Alpha" {
		t.Errorf("project = %q/%q, want p-1/Alpha", got.ProjectID, got.ProjectName)
	}
	if len(got.Labels) != 1 || got.Labels[0] != "bug" {
		t.Errorf("Labels = %v, want [bug]", got.Labels)
	}
	if len(got.Relations) != 1 || got.Relations[0].ToTicketID != "t-2" {
		t.Errorf("Relations = %+v, want one BLOCKED_BY -> t-2", got.Relations)
	}
	if len(got.AssignedMemberIDs) != 1 || got.AssignedMemberIDs[0] != "acc-1" {
		t.Errorf("AssignedMemberIDs = %v, want [acc-1]", got.AssignedMemberIDs)
	}
	if ids := resp.MembersByProject["p-1"]; len(ids) != 2 {
		t.Errorf("MembersByProject[p-1] = %v, want 2 members", ids)
	}
	if len(resp.Projects) != 1 || resp.Projects[0].ID != "p-1" {
		t.Errorf("Projects = %+v, want [p-1]", resp.Projects)
	}
}

func TestExecute_SkipsForbiddenProjects(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}, {ID: "p-2", Name: "Beta"}}, 2, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "trk-" + projectID, ProjectID: projectID, Integration: tickettracker.IntegrationInternal},
			}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, trackerID string, _, _ int) ([]ticket.Ticket, int, error) {
			return []ticket.Ticket{{ID: "t-" + trackerID, TicketTrackerID: trackerID, Name: "x"}}, 1, nil
		},
		ListLabelsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Label, int, error) { return nil, 0, nil },
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	perms := &testutil.MockPermissionEnforcer{
		CanInProjectFn: func(_ context.Context, _, projectID, _, _ string) error {
			if projectID == "p-2" {
				return output.ErrForbidden
			}
			return nil
		},
	}

	uc := newBoardUseCase(projects, trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockProjectMemberRepository{}, perms)
	resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Projects) != 1 || resp.Projects[0].ID != "p-1" {
		t.Fatalf("Projects = %+v, want only p-1 (p-2 forbidden)", resp.Projects)
	}
	if _, ok := resp.MembersByProject["p-2"]; ok {
		t.Errorf("MembersByProject should omit forbidden project p-2")
	}
	if len(resp.Tickets) != 1 {
		t.Errorf("Tickets len = %d, want 1 (only from p-1)", len(resp.Tickets))
	}
}

func TestExecute_MyRoleByProject(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}}, 1, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "trk-int", ProjectID: projectID, Integration: tickettracker.IntegrationInternal},
			}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Ticket, int, error) { return nil, 0, nil },
	}
	prjMembers := &testutil.MockProjectMemberRepository{
		ListFn: func(_ context.Context, projectID string) ([]project.Member, error) {
			return []project.Member{{ProjectID: projectID, AccountID: "acc-1", RoleID: "role-admin"}}, nil
		},
	}
	roles := &testutil.MockProjectRoleRepository{
		ListRolesFn: func(_ context.Context) ([]project.Role, error) {
			return []project.Role{{ID: "role-admin", Name: "admin"}}, nil
		},
	}

	uc := getboard.NewUseCase(projects, trackers, tickets, &testutil.MockTicketMemberRepository{}, prjMembers, roles, &testutil.MockPermissionEnforcer{}, &fakeThreads{})
	resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := resp.MyRoleByProject["p-1"]; got != "admin" {
		t.Errorf("MyRoleByProject[p-1] = %q, want admin", got)
	}
}

// TestExecute_MyRoleByProject_OmitsNonMembers covers the org-owner case: the
// caller can read the board but has no prj_members row, so no role is exposed.
func TestExecute_MyRoleByProject_OmitsNonMembers(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}}, 1, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "trk-int", ProjectID: projectID, Integration: tickettracker.IntegrationInternal},
			}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Ticket, int, error) { return nil, 0, nil },
	}
	prjMembers := &testutil.MockProjectMemberRepository{
		ListFn: func(_ context.Context, projectID string) ([]project.Member, error) {
			return []project.Member{{ProjectID: projectID, AccountID: "acc-2", RoleID: "role-admin"}}, nil
		},
	}
	roles := &testutil.MockProjectRoleRepository{
		ListRolesFn: func(_ context.Context) ([]project.Role, error) {
			return []project.Role{{ID: "role-admin", Name: "admin"}}, nil
		},
	}

	uc := getboard.NewUseCase(projects, trackers, tickets, &testutil.MockTicketMemberRepository{}, prjMembers, roles, &testutil.MockPermissionEnforcer{}, &fakeThreads{})
	resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := resp.MyRoleByProject["p-1"]; ok {
		t.Errorf("MyRoleByProject should omit p-1 for a non-member caller, got %q", resp.MyRoleByProject["p-1"])
	}
}

func TestExecute_ProjectFilterRestrictsToOne(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		ListFn: func(_ context.Context, _, _ int) ([]project.Summary, int, error) {
			return []project.Summary{{ID: "p-1", Name: "Alpha"}, {ID: "p-2", Name: "Beta"}}, 2, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, projectID string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{
				{ID: "trk-" + projectID, ProjectID: projectID, Integration: tickettracker.IntegrationInternal},
			}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		ListByTrackerFn: func(_ context.Context, trackerID string, _, _ int) ([]ticket.Ticket, int, error) {
			return []ticket.Ticket{{ID: "t-" + trackerID, TicketTrackerID: trackerID, Name: "x"}}, 1, nil
		},
		ListLabelsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Label, int, error) { return nil, 0, nil },
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}

	uc := newBoardUseCase(projects, trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockProjectMemberRepository{}, &testutil.MockPermissionEnforcer{})
	resp, err := uc.Execute(context.Background(), getboard.Command{AccountID: "acc-1", ProjectID: "p-2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Projects) != 1 || resp.Projects[0].ID != "p-2" {
		t.Fatalf("Projects = %+v, want only p-2", resp.Projects)
	}
}
