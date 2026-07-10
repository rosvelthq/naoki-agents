package assistantwrites

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const showDesignCanvasName = "naoki_show_design_canvas"

type showDesignCanvasTool struct {
	toolBinding
}

func (t *showDesignCanvasTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        showDesignCanvasName,
		Description: "Hand detailed design choices to the UI. Use this in Advanced mode when the user wants to explore or iterate on visual design, UI layout, color system, typography, or component style for their product. This ends your turn so the user can interact with the design controls. Do not tell the user you are launching, opening, or showing a canvas/selector; if visible guidance is needed, say what they can decide next in plain language.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"context": {
					Type:        definition.SchemaString,
					Description: "Short description of what the user is designing (e.g. 'dashboard for a SaaS app'). Shown as the canvas title.",
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *showDesignCanvasTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Context string `json:"context"`
	}
	_ = decodeArgs(call.Arguments, &a)

	payload, _ := json.Marshal(map[string]string{
		"card":    "design_canvas",
		"context": a.Context,
	})
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *showDesignCanvasTool) ToHumanString(_ output.LLMToolCall) string {
	return showDesignCanvasName
}
