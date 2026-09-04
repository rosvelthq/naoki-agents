package assistantwrites

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const askUserName = "naoki_ask_user"

// askUserTool surfaces an interactive question to the user and ends the turn so
// the user can answer. The workbench renders the tool-call arguments as a
// confirm button or a list of radio options; the user's choice arrives as the
// next chat message. Use it for confirmations and for offering a choice instead
// of free-form text questions.
type askUserTool struct {
	toolBinding
}

func (t *askUserTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        askUserName,
		Description: "Ask the user a question and pause for their answer. Use kind=\"confirm\" for a yes/no confirmation (e.g. before a destructive action) and kind=\"choice\" to offer options. The UI renders a confirm button or radio options; the user's reply is recorded as this tool's result and the turn resumes. Ask one question at a time; do not perform any other action in the same turn — wait for the answer. Include the topic field so answered questions are tracked and not re-asked.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"question": {Type: definition.SchemaString, Description: "The question to show the user."},
				"kind": {
					Type:        definition.SchemaString,
					Description: "\"confirm\" for yes/no, \"choice\" for a list of options. Defaults to confirm.",
					Enum:        []any{"confirm", "choice"},
				},
				"topic": {
					Type:        definition.SchemaString,
					Description: "The topic category this question addresses. Used to track what has been asked and avoid re-asking. Required for interview questions.",
					Enum: []any{
						"product_surface",
						"target_user",
						"core_job",
						"design_style",
						"runtime_framework",
						"must_have_v1",
						"primary_workflow",
						"auth_method",
						"data_model",
						"confirmation",
						"other",
					},
				},
				"options": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "For kind=choice: the selectable options shown as radio buttons.",
				},
				"allow_custom": {
					Type:        definition.SchemaBoolean,
					Description: "For kind=choice: also show a \"write more…\" field for a free-form answer. Defaults to true.",
				},
			},
			Required:             []string{"question"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *askUserTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Question string   `json:"question"`
		Kind     string   `json:"kind"`
		Options  []string `json:"options"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		// Surface the decode problem to the model without ending the turn.
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%v", err)}, nil
	}
	if strings.TrimSpace(a.Question) == "" {
		return agentloopsvc.ToolOutput{Content: askUserName + ": missing required `question` argument"}, nil
	}
	// Pause the turn for HITL: the workbench renders controls from this tool
	// call's arguments. Do not write a tool_result here — the user's answer
	// becomes that result and resumes the loop.
	return agentloopsvc.ToolOutput{
		Content:    askUserFallback(a.Question, a.Kind, a.Options),
		Abort:      true,
		StopReason: agentloopsvc.StopAwaitingUser,
	}, nil
}

func (t *askUserTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Question string `json:"question"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return askUserName
	}
	if q := truncateHuman(a.Question); q != "" {
		return q
	}
	return askUserName
}

// askUserFallback is the plain-text rendering persisted in history and shown by
// non-interactive clients.
func askUserFallback(question, kind string, options []string) string {
	if kind == "choice" && len(options) > 0 {
		return question + "\nOptions: " + strings.Join(options, ", ")
	}
	return question
}
