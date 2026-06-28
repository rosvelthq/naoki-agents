package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	"naokiagents/service/core/ports/output"
)

const deleteTicketName = "naoki_delete_ticket"

type deleteTicketTool struct {
	toolBinding
}

func (t *deleteTicketTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        deleteTicketName,
		Description: "Delete a ticket. Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id": {Type: definition.SchemaString, Description: "Ticket UUID."},
				"confirm":   {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteTicketTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID string `json:"ticket_id"`
			Confirm  bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", deleteTicketName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting ticket %s", a.TicketID)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteTicket.Execute(ctx, deleteticket.Command{
			OrganizationID: t.orgID,
			TicketID:       a.TicketID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted ticket %s.", a.TicketID), nil
	})
}

func (t *deleteTicketTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		TicketID string `json:"ticket_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteTicketName
	}
	if id := truncateHuman(a.TicketID); id != "" {
		return id
	}
	return deleteTicketName
}
