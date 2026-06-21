package listtickets

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "naoki_list_tickets"

const (
	defaultLimit = 20
	maxLimit     = 50
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "List tickets in the job project (default) or organization. Organization scope scans at most 10 projects. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"scope": {
					Type: definition.SchemaString,
					Enum: []any{"project", "organization"},
				},
				"status": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "Optional status filter. Default excludes DONE, DELIVERED, and CANCELLED (use naoki_get_ticket for those).",
				},
				"query": {Type: definition.SchemaString, Description: "Optional substring filter on name and description."},
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxLimit)),
					Default: float64(defaultLimit),
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
