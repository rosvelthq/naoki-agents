package assistantreads

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const (
	listTicketsName  = "naoki_list_tickets"
	listDefaultLimit = 20
	listMaxLimit     = 50
)

type listTicketsTool struct {
	toolBinding
}

func (t *listTicketsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listTicketsName,
		Description: "List tickets in the user's organization. Optionally filter by project_id, status, or text query. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id": {Type: definition.SchemaString, Description: "Optional project UUID to limit results."},
				"status": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "Optional status filter. Default excludes DONE, DELIVERED, and CANCELLED (use naoki_get_ticket for those).",
				},
				"query": {Type: definition.SchemaString, Description: "Optional substring filter on name and description."},
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(listMaxLimit)),
					Default: float64(listDefaultLimit),
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listTicketsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID string   `json:"project_id"`
			Status    []string `json:"status"`
			Query     string   `json:"query"`
			Limit     int      `json:"limit"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		limit := a.Limit
		if limit <= 0 {
			limit = listDefaultLimit
		}
		if limit > listMaxLimit {
			limit = listMaxLimit
		}
		statuses := make([]ticket.Status, 0, len(a.Status))
		for _, s := range a.Status {
			statuses = append(statuses, ticket.Status(s))
		}
		rows, err := ticketcontext.ListTicketsInOrg(ctx, t.svc.loaders(), t.orgID, ticketcontext.ListTicketsInOrgInput{
			ProjectID: a.ProjectID,
			Status:    statuses,
			Query:     a.Query,
			Limit:     limit,
		})
		if err != nil {
			return "", err
		}
		return ticketcontext.FormatListTickets(rows, t.scope()), nil
	})
}

func (t *listTicketsTool) ToHumanString(_ output.LLMToolCall) string { return listTicketsName }
