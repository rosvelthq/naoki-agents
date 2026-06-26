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

const listRelationsName = "naoki_list_relations"

type listRelationsTool struct {
	toolBinding
}

func (t *listRelationsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listRelationsName,
		Description: "List ticket relations (dependencies, blockers, etc.) for a ticket. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString, Description: "Ticket UUID."},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listRelationsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", listRelationsName)
		}
		scope := t.scope()
		rows, err := ticketcontext.ListRelations(ctx, t.svc.loaders(), scope, a.TicketID)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		return ticketcontext.FormatRelations(rows, scope), nil
	})
}

func (t *listRelationsTool) ToHumanString(_ output.LLMToolCall) string { return listRelationsName }
