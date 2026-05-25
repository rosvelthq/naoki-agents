package reportproblem

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "report_problem"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Report a security vulnerability, hardcoded secret, critical regression, or dangerous misconfiguration immediately. severity: low, medium, high, or critical. Do not fix silently. Exits with status CRITICAL_PROBLEM.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"description": {Type: definition.SchemaString},
				"severity":    {Type: definition.SchemaString},
			},
			Required:             []string{"description", "severity"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
