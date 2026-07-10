package assistantplan

import (
	"context"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const chooseDesignStyleExtendedName = "naoki_choose_design_style_extended"

type chooseDesignStyleExtendedTool struct {
	toolBinding
}

func (t *chooseDesignStyleExtendedTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        chooseDesignStyleExtendedName,
		Description: "Hand extended visual design choices to the UI for Simple mode. It presents three sections — visual style, color mood, and information density — and ends your turn so the user can choose. Call this once at the start of a new-product flow in Simple mode, before naoki_create_project_simple. Do not use it in place of naoki_choose_design_style (which is for Advanced/Plan mode). Do not tell the user you are launching, opening, or showing a canvas/selector; if visible guidance is needed, say what they can decide next in plain language.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *chooseDesignStyleExtendedTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	card, err := designStyleExtendedCardPayload()
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return agentloopsvc.ToolOutput{
		Content:    card,
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *chooseDesignStyleExtendedTool) ToHumanString(call output.LLMToolCall) string {
	return chooseDesignStyleExtendedName
}
