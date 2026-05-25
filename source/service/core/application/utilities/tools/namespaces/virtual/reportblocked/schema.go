package reportblocked

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "report_blocked"

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Report when an external dependency blocks progress (API down, missing credentials, unavailable service, prerequisite not done). Do not work around infrastructure failures. Exits with status BLOCKED_EXTERNAL.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"reason": {Type: definition.SchemaString},
			},
			Required:             []string{"reason"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
