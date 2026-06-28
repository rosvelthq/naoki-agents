package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/core/ports/output"
)

const updateTicketName = "naoki_update_ticket"

type updateTicketTool struct {
	toolBinding
}

func (t *updateTicketTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        updateTicketName,
		Description: "Update a ticket's name, description, priority, or assigned agent. Only provided fields change. To unassign the agent pass assigned_agent_id as an empty string.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"ticket_id":         {Type: definition.SchemaString, Description: "Ticket UUID."},
				"name":              {Type: definition.SchemaString, Description: "New title."},
				"description":       {Type: definition.SchemaString, Description: "New description."},
				"priority":          {Type: definition.SchemaInteger, Description: "New priority (lower is higher priority)."},
				"assigned_agent_id": {Type: definition.SchemaString, Description: "Agent UUID to assign, or empty string to clear the assignment."},
			},
			Required:             []string{"ticket_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *updateTicketTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			TicketID        string  `json:"ticket_id"`
			Name            *string `json:"name"`
			Description     *string `json:"description"`
			Priority        *int    `json:"priority"`
			AssignedAgentID *string `json:"assigned_agent_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.TicketID == "" {
			return toolFeedback("%s: missing required `ticket_id` argument", updateTicketName)
		}
		resp, err := t.svc.deps.UpdateTicket.Execute(ctx, updateticket.Command{
			OrganizationID:  t.orgID,
			TicketID:        a.TicketID,
			Name:            a.Name,
			Description:     a.Description,
			Priority:        a.Priority,
			AssignedAgentID: a.AssignedAgentID,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated ticket %s (%q), status %s.", resp.ID, resp.Name, resp.Status), nil
	})
}

func (t *updateTicketTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		TicketID string `json:"ticket_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return updateTicketName
	}
	if id := truncateHuman(a.TicketID); id != "" {
		return id
	}
	return updateTicketName
}
