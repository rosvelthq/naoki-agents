package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found: %s", cmd.ProjectID)
	}

	items, total, err := u.actionRuns.ListByProject(ctx, cmd.ProjectID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list action runs: %w", err)
	}

	out := make([]RunSummary, len(items))
	for i, run := range items {
		out[i] = RunSummary{
			ID:            run.ID,
			ProjectID:     run.ProjectID,
			TicketID:      run.TicketID,
			ActionKind:    run.ActionKind,
			OccurrenceKey: run.OccurrenceKey,
			Status:        run.Status,
			CurrentStep:   run.CurrentStep,
			JobID:         run.JobID,
			ErrorCode:     run.ErrorCode,
			ErrorMessage:  run.ErrorMessage,
			CreatedAt:     run.CreatedAt,
			UpdatedAt:     run.UpdatedAt,
		}
	}
	return Response{Items: out, Total: total}, nil
}
