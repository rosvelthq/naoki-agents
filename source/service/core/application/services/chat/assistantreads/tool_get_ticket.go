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

const getTicketName = "naoki_get_ticket"

type getTicketTool struct {
	toolBinding
}

func (t *getTicketTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        getTicketName,
		Description: "Read a ticket snapshot: status, description, labels, relations summary, thread ids, recent activity, latest evaluation excerpt.",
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

func (t *getTicketTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", getTicketName)
		}
		scope := t.scope()
		snap, err := ticketcontext.LoadTicket(ctx, t.svc.loaders(), scope, a.TicketID)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		return ticketcontext.FormatForLLM(snap, scope), nil
	})
}

func (t *getTicketTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		TicketID string `json:"ticket_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return getTicketName
	}
	if id := truncateHuman(a.TicketID); id != "" {
		return id
	}
	return getTicketName
}
