package assistantwrites

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const showBackendCanvasName = "naoki_show_backend_canvas"

type showBackendCanvasTool struct {
	toolBinding
}

func (t *showBackendCanvasTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        showBackendCanvasName,
		Description: "Hand backend architecture choices to the UI. Use this in Advanced mode when the user wants to design or explore their API, data model, services, integrations, auth, or backend runtime. This ends your turn so the user can interact with the architecture controls. Do not ask about cloud infrastructure or deployment targets. Do not tell the user you are launching, opening, or showing a canvas/selector; if visible guidance is needed, say what they can decide next in plain language.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"context": {
					Type:        definition.SchemaString,
					Description: "Short description of what the user is designing (e.g. 'REST API for a marketplace'). Shown as the canvas title.",
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *showBackendCanvasTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Context string `json:"context"`
	}
	_ = decodeArgs(call.Arguments, &a)

	payload, _ := json.Marshal(map[string]string{
		"card":    "backend_canvas",
		"context": a.Context,
	})
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *showBackendCanvasTool) ToHumanString(_ output.LLMToolCall) string {
	return showBackendCanvasName
}
