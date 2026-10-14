package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/ports/output"
)

const createTicketName = "naoki_create_ticket"

type createTicketTool struct {
	toolBinding
}

func (t *createTicketTool) Schema() output.ToolSchema {
	description := "Create a ticket in a project. Provide either project_id (the ticket is added to the project's default tracker) or tracker_id. Returns the new ticket id and status."
	if t.scope != nil {
		description = "File a ticket in this session's project — use it for follow-up work that should not happen in this thread. Omit project_id/tracker_id to use this session's project and its default tracker; other projects are refused. Returns the new ticket id and status."
	}
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createTicketName,
		Description: description,
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id":  {Type: definition.SchemaString, Description: "Project UUID. The ticket lands in the project's default tracker. Ignored when tracker_id is set."},
				"tracker_id":  {Type: definition.SchemaString, Description: "Tracker UUID. Use when the project has multiple trackers."},
				"name":        {Type: definition.SchemaString, Description: "Ticket title."},
				"description": {Type: definition.SchemaString, Description: "Ticket description / acceptance criteria."},
				"priority":    {Type: definition.SchemaInteger, Description: "Optional priority (lower is higher priority)."},
			},
			Required:             []string{"name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createTicketTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID   string `json:"project_id"`
			TrackerID   string `json:"tracker_id"`
			Name        string `json:"name"`
			Description string `json:"description"`
			Priority    *int   `json:"priority"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" {
			return toolFeedback("%s: missing required `name` argument", createTicketName)
		}
		var trackerID string
		switch {
		case t.scope != nil:
			resolved, msg, err := t.svc.scopedTracker(ctx, t.scope, a.TrackerID, a.ProjectID, createTicketName)
			if err != nil {
				return "", err
			}
			if msg != "" {
				return msg, nil
			}
			trackerID = resolved
		case a.TrackerID != "":
			trackerID = a.TrackerID
		default:
			resolved, msg, err := t.svc.resolveTracker(ctx, a.ProjectID)
			if err != nil {
				return "", err
			}
			if msg != "" {
				return msg, nil
			}
			trackerID = resolved
		}
		resp, err := t.svc.deps.CreateTicket.Execute(ctx, createticket.Command{
			AccountID:   t.accountID,
			TrackerID:   trackerID,
			Name:        a.Name,
			Description: a.Description,
			Priority:    a.Priority,
		})
		if err != nil {
			return "", err
		}
		t.recordSpawn(context.WithoutCancel(ctx), resp.ID, "ticket", resp.Name)
		return fmt.Sprintf("Created ticket %s (%q), status %s.", resp.ID, resp.Name, resp.Status), nil
	})
}

func (t *createTicketTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createTicketName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createTicketName
}
