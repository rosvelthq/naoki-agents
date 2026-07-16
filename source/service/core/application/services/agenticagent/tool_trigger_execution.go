package agenticagent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/jobenqueue"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const triggerExecutionName = "naoki_trigger_execution"

// triggerExecutionTool enqueues a TICKETS_EXECUTION pipeline job (D-12): the
// heavy code work runs async on the pipeline, never inside the chat turn.
type triggerExecutionTool struct {
	svc    *service
	ticket *ticket.Ticket
}

func (t *triggerExecutionTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: triggerExecutionName,
		Description: "Enqueue the async execution pipeline job for a ticket (code changes, builds, PR updates run there). " +
			"Defaults to this thread's ticket; pass ticket_id to target another ticket. " +
			"The job reports progress on the ticket, not in this chat — tell the user it was queued.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString, Description: "Ticket UUID. Defaults to the ticket this thread is anchored to."},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *triggerExecutionTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		TicketID string `json:"ticket_id"`
	}
	if len(call.Arguments) > 0 {
		if err := json.Unmarshal([]byte(call.Arguments), &a); err != nil {
			return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: invalid arguments: %v", triggerExecutionName, err)}, nil
		}
	}
	ticketID := strings.TrimSpace(a.TicketID)
	if ticketID == "" && t.ticket != nil {
		ticketID = t.ticket.ID
	}
	if ticketID == "" {
		return agentloopsvc.ToolOutput{Content: triggerExecutionName + ": ticket_id is required"}, nil
	}

	tk, err := t.svc.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("Ticket %s was not found in this organization.", ticketID)}, nil
	}
	if tk.IsInteractive() {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("Ticket %s is an interactive session — it has no execution pipeline.", ticketID)}, nil
	}
	tracker, err := t.svc.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("Tracker for ticket %s was not found.", ticketID)}, nil
	}

	stored, err := t.svc.dispatch.Enqueue(ctx, execenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: tracker.OrganizationID},
		TicketID:         ticketID,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("Could not enqueue execution for ticket %s: %v", ticketID, err)}, nil
	}
	return agentloopsvc.ToolOutput{Content: fmt.Sprintf("Execution job %s queued for ticket %s (%q).", stored[0].ID, tk.ID, tk.Name)}, nil
}

func (t *triggerExecutionTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		TicketID string `json:"ticket_id"`
	}
	if err := json.Unmarshal([]byte(call.Arguments), &a); err == nil && a.TicketID != "" {
		return "trigger execution → " + a.TicketID
	}
	return triggerExecutionName
}
