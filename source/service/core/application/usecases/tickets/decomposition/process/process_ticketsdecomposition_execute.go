package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	proclib "naokiagents/service/core/application/usecases/tickets/decomposition/process/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.JobID == "" {
		return Response{}, errors.New("processdecomposition: JobID is required")
	}
	if cmd.TicketID == "" {
		return Response{}, errors.New("processdecomposition: TicketID is required")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition), Action: broadcastutil.ActionLoadingContext,
	})
	parent, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get parent ticket: %w", err)
	}
	if parent == nil {
		return Response{}, fmt.Errorf("parent ticket not found: %s", cmd.TicketID)
	}

	// TODO(jobs-phase): load prior evaluation from cmd.EvaluationRef via tkt_events.
	var eval *ticket.Evaluation

	user := proclib.BuildUserPrompt(parent, eval)
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	resp, err := u.llm.Complete(ctx, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: proclib.SystemPrompt},
		{Role: output.LLMRoleUser, Content: user},
	}, output.LLMCompleteOptions{Model: u.cfg.Model})
	if err != nil {
		return Response{}, fmt.Errorf("llm: %w", err)
	}
	if strings.TrimSpace(resp.Content) == "" {
		return Response{}, errors.New("llm: empty completion")
	}

	parsed, err := proclib.ParseDecomposition(resp.Content)
	if err != nil {
		return Response{}, err
	}
	return Response{
		JobID:     cmd.JobID,
		ParentID:  parent.ID,
		Children:  parsed.Children,
		Summary:   parsed.Summary,
		Reasoning: parsed.Reasoning,
	}, nil
}
