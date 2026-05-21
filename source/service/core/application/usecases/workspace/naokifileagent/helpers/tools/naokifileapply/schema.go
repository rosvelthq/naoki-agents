package naokifileapply

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Apply a full NAOKIFILE from JSON and store canonical YAML.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"compiler":  {Type: definition.SchemaString},
				"tag":       {Type: definition.SchemaString},
				"image":     {Type: definition.SchemaObject},
				"workflows": {Type: definition.SchemaObject},
			},
			Required:             []string{"compiler", "tag", "image"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
