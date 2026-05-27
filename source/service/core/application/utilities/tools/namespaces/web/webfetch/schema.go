package webfetch

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "web_fetch"

const (
	defaultMaxChars = 50_000
	hardMaxChars    = 200_000
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        Name,
		Description: "Fetch and extract readable content from one http or https URL. " +
			"Do not use for local files (file://) — use read_file instead. " +
			"Returns JSON (url, title, content, source).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"url": {
					Type:        definition.SchemaString,
					Description: "Absolute http or https URL to fetch.",
				},
				"max_chars": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(hardMaxChars)),
					Default: float64(defaultMaxChars),
				},
			},
			Required:             []string{"url"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
