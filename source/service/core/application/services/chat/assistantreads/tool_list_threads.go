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

const listThreadsName = "naoki_list_threads"

type listThreadsTool struct {
	toolBinding
}

func (t *listThreadsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listThreadsName,
		Description: "List discussion threads on a ticket. Read-only.",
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

func (t *listThreadsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", listThreadsName)
		}
		threads, err := ticketcontext.ListThreads(ctx, t.svc.loaders(), t.scope(), a.TicketID)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		return ticketcontext.FormatThreads(threads), nil
	})
}

func (t *listThreadsTool) ToHumanString(_ output.LLMToolCall) string { return listThreadsName }
