package assistantwrites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const transitionTicketName = "naoki_transition_ticket"

type transitionTicketTool struct {
	toolBinding
}

func ticketStatusEnum() []any {
	return []any{
		string(ticket.StatusBacklog),
		string(ticket.StatusToDo),
		string(ticket.StatusInProgress),
		string(ticket.StatusInReview),
		string(ticket.StatusBlocked),
		string(ticket.StatusDone),
		string(ticket.StatusDelivered),
		string(ticket.StatusCancelled),
	}
}

func (t *transitionTicketTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        transitionTicketName,
		Description: "Change a ticket's status (move it across the board). Not every transition is allowed; if the move is rejected, explain the reason to the user. Use naoki_update_ticket for name/description/priority/assignment.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString, Description: "Ticket UUID."},
				"status": {
					Type:        definition.SchemaString,
					Description: "Target status.",
					Enum:        ticketStatusEnum(),
				},
				"reason": {Type: definition.SchemaString, Description: "Optional short reason for the transition."},
			},
			Required:             []string{"ticket_id", "status"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *transitionTicketTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
			Status   string `json:"status"`
			Reason   string `json:"reason"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" || a.Status == "" {
			return toolFeedback("%s: `ticket_id` and `status` are required", transitionTicketName)
		}
		next := ticket.Status(strings.ToUpper(strings.TrimSpace(a.Status)))
		if t.svc.deps.Tickets != nil {
			tk, err := t.svc.deps.Tickets.GetByID(ctx, a.TicketID)
			if err != nil {
				return "", fmt.Errorf("get ticket: %w", err)
			}
			if tk != nil && tk.IsInteractive() {
				return fmt.Sprintf(
					"Ticket %s is an interactive session — status changes must use the session transition API (POST /v1/sessions/{id}/transition), not naoki_transition_ticket.",
					a.TicketID,
				), nil
			}
		}
		reason := strings.TrimSpace(a.Reason)
		if reason == "" {
			reason = "assistant transition"
		}
		res, err := t.svc.deps.TicketMove.Move(ctx, a.TicketID, ticket.MoveCommand{
			Status:    next,
			Substatus: string(next),
			Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "assistant"},
			Reason:    reason,
		})
		if err != nil {
			switch {
			case errors.Is(err, ticketmove.ErrTicketNotFound):
				return fmt.Sprintf("Ticket %s was not found in this organization.", a.TicketID), nil
			case errors.Is(err, ticketmove.ErrInvalidMove), errors.Is(err, ticket.ErrPipelineNotAllowed):
				return fmt.Sprintf("Cannot move ticket %s to %s: %v", a.TicketID, next, err), nil
			default:
				return "", err
			}
		}
		return fmt.Sprintf("Ticket %s (%q) is now %s.", res.ID, res.Name, res.Status), nil
	})
}

func (t *transitionTicketTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		TicketID string `json:"ticket_id"`
		Status   string `json:"status"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return transitionTicketName
	}
	if a.TicketID != "" && a.Status != "" {
		return truncateHuman(a.TicketID + " → " + a.Status)
	}
	return transitionTicketName
}
