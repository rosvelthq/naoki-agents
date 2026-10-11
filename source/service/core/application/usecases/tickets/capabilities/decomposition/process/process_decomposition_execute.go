package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	evalappend "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/application/services/promptresolver"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.JobID == "" {
		return Response{}, errors.New("processdecomposition: JobID is required")
	}
	if cmd.TicketID == "" {
		return Response{}, errors.New("processdecomposition: TicketID is required")
	}
	if strings.TrimSpace(cmd.EvaluationRef) == "" {
		return Response{}, errors.New("processdecomposition: EvaluationRef is required")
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
	if parent.IsInteractive() {
		return Response{}, fmt.Errorf("%w: ticket %s", ticket.ErrPipelineNotAllowed, parent.ID)
	}
	// The project only attributes the usage: a tracker that cannot be read
	// leaves it empty rather than failing the decomposition.
	projectID := ""
	if u.trackers != nil {
		if tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID); err == nil && tracker != nil {
			projectID = tracker.ProjectID
		}
	}

	evalContext, err := u.evaluationContext(ctx, cmd.TicketID, cmd.EvaluationRef)
	if err != nil {
		return Response{}, err
	}

	system, err := u.resolveSystemPrompt(ctx, parent)
	if err != nil {
		return Response{}, err
	}

	user := proclib.BuildUserPrompt(parent, evalContext)
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	resp, err := u.completer.Complete(ctx, u.llm, llmusage.Attribution{
		OrganizationID: parent.OrganizationID,
		ProjectID:      projectID,
		TurnKind:       llmusage.TurnKindTicketDecomposition,
		PlateKind:      llmusage.PlateTicket,
		PlateID:        parent.ID,
		JobID:          cmd.JobID,
	}, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: system},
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

func (u *UseCase) resolveSystemPrompt(ctx context.Context, parent *ticket.Ticket) (string, error) {
	if u.promptResolver == nil {
		return proclib.SystemPrompt, nil
	}
	tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
	}
	linkIDs := []string{}
	if u.links != nil {
		links, err := u.links.ListByProject(ctx, tracker.ProjectID)
		if err != nil {
			return "", fmt.Errorf("list repo links: %w", err)
		}
		linkIDs = make([]string, 0, len(links))
		for _, l := range links {
			linkIDs = append(linkIDs, l.ID)
		}
	}
	agentID := ""
	if parent.AssignedAgentID != nil {
		agentID = *parent.AssignedAgentID
	}
	system, err := u.promptResolver.ResolveSystem(ctx, promptresolver.Input{
		AgentID:     agentID,
		ProjectID:   tracker.ProjectID,
		RepoLinkIDs: linkIDs,
		JobKind:     string(job.KindDecomposition),
		Ticket:      parent,
	})
	if err != nil {
		return "", fmt.Errorf("resolve system prompt: %w", err)
	}
	return system, nil
}

func (u *UseCase) evaluationContext(ctx context.Context, ticketID, evaluationRef string) (string, error) {
	ev, err := u.events.GetByID(ctx, evaluationRef)
	if err != nil {
		return "", fmt.Errorf("get evaluation event %s: %w", evaluationRef, err)
	}
	if ev == nil {
		return "", fmt.Errorf("evaluation event not found: %s", evaluationRef)
	}
	if ev.TicketID != ticketID {
		return "", fmt.Errorf("evaluation event %s belongs to ticket %s, want %s", evaluationRef, ev.TicketID, ticketID)
	}
	if ev.Kind != ticketevent.KindEvaluated {
		return "", fmt.Errorf("event %s is %s, want %s", evaluationRef, ev.Kind, ticketevent.KindEvaluated)
	}
	msg := evalappend.TechnicalMessage(ev.Payload)
	if strings.TrimSpace(msg) == "" {
		return "", fmt.Errorf("evaluation event %s has empty technical_message", evaluationRef)
	}
	return msg, nil
}
