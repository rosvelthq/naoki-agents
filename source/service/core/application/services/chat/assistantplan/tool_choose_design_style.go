package assistantplan

import (
	"context"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const chooseDesignStyleName = "naoki_choose_design_style"

type chooseDesignStyleTool struct {
	toolBinding
}

func (t *chooseDesignStyleTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        chooseDesignStyleName,
		Description: "Hand visual style choice to the UI for a UI product. It lists the available styles (e.g. Minimal, Neobrutalism) and ends your turn so the user can pick one; if they skip, the default style (Minimal) is used. Call this once for UI products during planning, before naoki_plan_backlog, instead of asking the style in prose or with naoki_ask_user. It does not create or persist anything. Skip it for backend/API products, which have no UI. Do not tell the user you are launching, opening, or showing a canvas/selector; if visible guidance is needed, say what they can decide next in plain language.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *chooseDesignStyleTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	card, err := designStyleCardPayload()
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	// Hand the turn back so the workbench renders the picker canvas; it disappears
	// once the user selects a style (or skips), and the chosen key travels with the
	// project-create request.
	return agentloopsvc.ToolOutput{
		Content:    card,
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *chooseDesignStyleTool) ToHumanString(call output.LLMToolCall) string {
	return chooseDesignStyleName
}
