package assistantreads

import (
	"context"
	"encoding/json"
	"errors"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const listActivityName = "naoki_list_activity"

type listActivityTool struct {
	toolBinding
}

func (t *listActivityTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listActivityName,
		Description: "List recent activity events on a ticket. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString, Description: "Ticket UUID."},
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(50.0),
					Default: 25,
				},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listActivityTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
			Limit    int    `json:"limit"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", listActivityName)
		}
		scope := t.scope()
		rows, err := ticketcontext.ListActivity(ctx, t.svc.loaders(), scope, a.TicketID, a.Limit)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		_, projectID, err := ticketcontext.ResolveTicket(ctx, t.svc.loaders(), scope, a.TicketID)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		return ticketcontext.FormatActivity(rows, scope, projectID), nil
	})
}

func (t *listActivityTool) ToHumanString(_ output.LLMToolCall) string { return listActivityName }
