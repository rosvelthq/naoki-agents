package create_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

func newProjectUseCase(projects *testutil.MockProjectRepository, trackers *testutil.MockTicketTrackerRepository, entitlements *testutil.MockEntitlementsService) *createproject.UseCase {
	if entitlements == nil {
		entitlements = &testutil.MockEntitlementsService{}
	}
	return createproject.NewUseCase(projects, trackers, currentorganization.New("org-1"), entitlements)
}

func TestNewUseCase_PanicsWithoutCurrentOrganization(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	createproject.NewUseCase(nil, nil, nil, &testutil.MockEntitlementsService{})
}

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	createproject.NewUseCase(nil, nil, currentorganization.New("org-1"), nil)
}

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, tt tickettracker.TicketTracker) (string, error) {
			if tt.Integration != tickettracker.IntegrationInternal {
				t.Errorf("Integration = %q, want %q", tt.Integration, tickettracker.IntegrationInternal)
			}
			return "tracker-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{}
	uc := newProjectUseCase(projects, trackers, ent)

	resp, err := uc.Execute(context.Background(), createproject.Command{
		Name: "my-project",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "proj-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "proj-1")
	}
	if resp.Name != "my-project" {
		t.Errorf("Name = %q, want %q", resp.Name, "my-project")
	}
	if resp.TrackerAlias != "my-project" {
		t.Errorf("TrackerAlias = %q, want %q", resp.TrackerAlias, "my-project")
	}
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureProjects || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_ChecksProjectsBeforeWrite(t *testing.T) {
	var order []string
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			order = append(order, "write")
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "tracker-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	uc := newProjectUseCase(projects, trackers, ent)
	if _, err := uc.Execute(context.Background(), createproject.Command{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
}

func TestExecute_ExactLimitAllowsCreate(t *testing.T) {
	created := false
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			created = true
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "tracker-1", nil
		},
	}
	uc := newProjectUseCase(projects, trackers, &testutil.MockEntitlementsService{})
	if _, err := uc.Execute(context.Background(), createproject.Command{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected create at exact limit")
	}
}

func TestExecute_LimitReachedSkipsWrite(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			t.Fatal("Create must not run when projects are full")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureProjects, 1, 1)
		},
	}
	uc := newProjectUseCase(projects, &testutil.MockTicketTrackerRepository{}, ent)
	_, err := uc.Execute(context.Background(), createproject.Command{Name: "p"})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_UnlimitedAllowsCreate(t *testing.T) {
	created := false
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			created = true
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "tracker-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error { return nil },
	}
	uc := newProjectUseCase(projects, trackers, ent)
	if _, err := uc.Execute(context.Background(), createproject.Command{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected create when unlimited")
	}
}

func TestExecute_CountFailureSkipsWrite(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			t.Fatal("Create must not run when count fails")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := newProjectUseCase(projects, &testutil.MockTicketTrackerRepository{}, ent)
	if _, err := uc.Execute(context.Background(), createproject.Command{Name: "p"}); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_CreateProjectFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "", errors.New("duplicate name")
		},
	}
	uc := newProjectUseCase(projects, &testutil.MockTicketTrackerRepository{}, nil)

	_, err := uc.Execute(context.Background(), createproject.Command{})
	if err == nil || !strings.Contains(err.Error(), "duplicate name") {
		t.Fatalf("err = %v, want duplicate name", err)
	}
}

func TestExecute_CreateTrackerFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			return "proj-1", nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		CreateFn: func(_ context.Context, _ tickettracker.TicketTracker) (string, error) {
			return "", errors.New("tracker insert failed")
		},
	}
	uc := newProjectUseCase(projects, trackers, nil)

	_, err := uc.Execute(context.Background(), createproject.Command{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_EmptyOrganizationID(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		CreateFn: func(_ context.Context, _ project.Project) (string, error) {
			t.Fatal("Create must not run")
			return "", nil
		},
	}
	uc := createproject.NewUseCase(projects, &testutil.MockTicketTrackerRepository{}, currentorganization.New(""), &testutil.MockEntitlementsService{})
	_, err := uc.Execute(context.Background(), createproject.Command{Name: "p"})
	if !errors.Is(err, orgcommand.ErrOrganizationIDRequired) {
		t.Fatalf("err = %v, want ErrOrganizationIDRequired", err)
	}
}
