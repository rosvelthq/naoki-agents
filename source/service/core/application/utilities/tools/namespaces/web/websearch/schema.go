package websearch

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "web_search"

const (
	defaultCount = 5
	maxCount     = 20
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Search the web. Returns JSON array of results (title, url, content, source).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"query": {Type: definition.SchemaString},
				"count": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxCount)),
					Default: float64(defaultCount),
				},
			},
			Required:             []string{"query"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
