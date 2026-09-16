package list_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	listactionruns "naokiagents/service/core/application/usecases/tickets/resources/actionruns/list"
	"naokiagents/service/core/domain/actionrun"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type fakeRuns struct {
	output.ActionRunRepository
	rows []actionrun.Run
}

func (f *fakeRuns) ListByProject(context.Context, string, int, int) ([]actionrun.Run, int, error) {
	return f.rows, len(f.rows), nil
}

func TestExecute_ListsProjectRuns(t *testing.T) {
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(context.Context, string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
	}
	runs := &fakeRuns{rows: []actionrun.Run{{
		ID:         "r-1",
		ProjectID:  "p-1",
		TicketID:   "t-1",
		ActionKind: actionrun.ActionKindSupabaseOnMerge,
		Status:     actionrun.StatusSucceeded,
		CreatedAt:  now,
		UpdatedAt:  now,
	}}}
	uc := listactionruns.NewUseCase(projects, runs)
	resp, err := uc.Execute(context.Background(), listactionruns.Command{ProjectID: "p-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 || resp.Items[0].ID != "r-1" {
		t.Fatalf("unexpected resp %+v", resp)
	}
}
