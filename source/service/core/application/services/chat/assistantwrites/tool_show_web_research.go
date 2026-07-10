package assistantwrites

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const showWebResearchName = "naoki_show_web_research"

type showWebResearchTool struct {
	toolBinding
}

func (t *showWebResearchTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        showWebResearchName,
		Description: "Open a web research panel for a specific query. Use this in Advanced mode when the user wants to explore a topic, compare technologies, or investigate before building. The panel renders in the UI; the agent continues its turn and can use web search tools to populate it.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"query": {
					Type:        definition.SchemaString,
					Description: "The research topic or question to investigate (e.g. 'best auth libraries for Next.js 15').",
				},
			},
			Required:             []string{"query"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *showWebResearchTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Query string `json:"query"`
	}
	_ = decodeArgs(call.Arguments, &a)

	payload, _ := json.Marshal(map[string]string{
		"card":  "web_research",
		"query": a.Query,
	})
	// Abort: false — the agent continues and uses web search tools to populate the panel.
	return agentloopsvc.ToolOutput{
		Content: string(payload),
	}, nil
}

func (t *showWebResearchTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Query string `json:"query"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil || a.Query == "" {
		return showWebResearchName
	}
	return truncateHuman(a.Query)
}
