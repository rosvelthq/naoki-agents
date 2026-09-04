package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const suggestActionsName = "naoki_suggest_actions"

// NavigationPages defines valid frontend navigation targets. The key is the
// page identifier passed in the action; the frontend uses this to route.
var NavigationPages = map[string]string{
	"task-detail":   "Navigate to a specific task/ticket detail view",
	"task-preview":  "Open the preview pane for a task",
	"project-tasks": "Navigate to a project's task list",
	"project":       "Navigate to a project overview",
	"agents":        "Navigate to the agents list",
	"agent-detail":  "Navigate to a specific agent's detail view",
	"skills":        "Navigate to the skills list",
	"settings":      "Navigate to project or organization settings",
}

// suggestActionsTool emits navigable action buttons to the chat UI. After
// creating a project, ticket, agent, or completing a significant action, call
// this tool to surface relevant next steps as clickable buttons. The workbench
// renders these as a card with buttons the user can click to navigate or
// perform follow-up actions.
type suggestActionsTool struct {
	toolBinding
}

func (t *suggestActionsTool) Schema() output.ToolSchema {
	pageEnums := make([]any, 0, len(NavigationPages))
	for k := range NavigationPages {
		pageEnums = append(pageEnums, k)
	}

	return definition.MustOutput(definition.ToolDefinition{
		Name: suggestActionsName,
		Description: "Show action buttons to the user for navigation or follow-up actions. " +
			"Call this after creating a project, ticket, or agent to offer relevant next steps " +
			"like \"View Preview\", \"Open Tasks\", \"Configure Settings\". The UI renders clickable " +
			"buttons; the user can click them to navigate or perform actions. " +
			"Use this instead of just listing IDs — make results actionable.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"title": {
					Type:        definition.SchemaString,
					Description: "Optional header text above the buttons (e.g., \"Project created successfully\").",
				},
				"description": {
					Type:        definition.SchemaString,
					Description: "Optional description text below the title.",
				},
				"buttons": {
					Type:        definition.SchemaArray,
					Description: "Array of action buttons to display. At least one required.",
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"label": {
								Type:        definition.SchemaString,
								Description: "Button text (e.g., \"View Preview\", \"Open Tasks\").",
							},
							"icon": {
								Type:        definition.SchemaString,
								Description: "Optional icon name (e.g., \"eye\", \"list\", \"settings\", \"external-link\", \"copy\", \"message-square\").",
							},
							"variant": {
								Type:        definition.SchemaString,
								Enum:        []any{"primary", "secondary"},
								Description: "Button style. Use \"primary\" for the main action, \"secondary\" for alternatives. Defaults to secondary.",
							},
							"action": {
								Type:        definition.SchemaObject,
								Description: "What happens when clicked.",
								Properties: map[string]*definition.ToolSchema{
									"type": {
										Type:        definition.SchemaString,
										Enum:        []any{"navigate", "open_url", "copy", "send_message"},
										Description: "Action type: navigate (go to app page), open_url (external link), copy (clipboard), send_message (send chat message).",
									},
									"page": {
										Type:        definition.SchemaString,
										Enum:        pageEnums,
										Description: "For navigate: the page to go to (task-detail, task-preview, project-tasks, project, agents, agent-detail, skills, settings).",
									},
									"params": {
										Type:                 definition.SchemaObject,
										Description:          "For navigate: parameters like {\"projectId\": \"...\", \"taskId\": \"...\"}.",
										AdditionalProperties: definition.Ptr(true),
									},
									"url": {
										Type:        definition.SchemaString,
										Description: "For open_url: the URL to open.",
									},
									"text": {
										Type:        definition.SchemaString,
										Description: "For copy: the text to copy to clipboard.",
									},
									"message": {
										Type:        definition.SchemaString,
										Description: "For send_message: the message to send in chat.",
									},
								},
								Required: []string{"type"},
							},
						},
						Required: []string{"label", "action"},
					},
				},
			},
			Required:             []string{"buttons"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

type suggestActionsArgs struct {
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Buttons     []suggestActionsButton `json:"buttons"`
}

type suggestActionsButton struct {
	Label   string               `json:"label"`
	Icon    string               `json:"icon"`
	Variant string               `json:"variant"`
	Action  suggestActionsAction `json:"action"`
}

type suggestActionsAction struct {
	Type    string            `json:"type"`
	Page    string            `json:"page"`
	Params  map[string]string `json:"params"`
	URL     string            `json:"url"`
	Text    string            `json:"text"`
	Message string            `json:"message"`
}

func (t *suggestActionsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a suggestActionsArgs
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: %v", suggestActionsName, err)}, nil
	}

	if len(a.Buttons) == 0 {
		return agentloopsvc.ToolOutput{Content: suggestActionsName + ": at least one button is required"}, nil
	}

	// Validate buttons
	validButtons := make([]map[string]any, 0, len(a.Buttons))
	for i, btn := range a.Buttons {
		if strings.TrimSpace(btn.Label) == "" {
			return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: button %d missing label", suggestActionsName, i)}, nil
		}

		action, err := validateAction(btn.Action)
		if err != nil {
			return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: button %d action error: %v", suggestActionsName, i, err)}, nil
		}

		buttonMap := map[string]any{
			"label":  btn.Label,
			"action": action,
		}
		if btn.Icon != "" {
			buttonMap["icon"] = btn.Icon
		}
		if btn.Variant == "primary" || btn.Variant == "secondary" {
			buttonMap["variant"] = btn.Variant
		}
		validButtons = append(validButtons, buttonMap)
	}

	// Build the card payload
	payload := map[string]any{
		"card":    "action_buttons",
		"buttons": validButtons,
	}
	if strings.TrimSpace(a.Title) != "" {
		payload["title"] = a.Title
	}
	if strings.TrimSpace(a.Description) != "" {
		payload["description"] = a.Description
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}

	// Return the payload; do NOT abort — the assistant can continue talking
	return agentloopsvc.ToolOutput{Content: string(jsonPayload)}, nil
}

func validateAction(a suggestActionsAction) (map[string]any, error) {
	result := map[string]any{"type": a.Type}

	switch a.Type {
	case "navigate":
		if a.Page == "" {
			return nil, fmt.Errorf("navigate action requires page")
		}
		if _, ok := NavigationPages[a.Page]; !ok {
			return nil, fmt.Errorf("invalid page: %s", a.Page)
		}
		result["page"] = a.Page
		if len(a.Params) > 0 {
			result["params"] = a.Params
		} else {
			result["params"] = map[string]string{}
		}

	case "open_url":
		if a.URL == "" {
			return nil, fmt.Errorf("open_url action requires url")
		}
		result["url"] = a.URL

	case "copy":
		if a.Text == "" {
			return nil, fmt.Errorf("copy action requires text")
		}
		result["text"] = a.Text

	case "send_message":
		if a.Message == "" {
			return nil, fmt.Errorf("send_message action requires message")
		}
		result["message"] = a.Message

	default:
		return nil, fmt.Errorf("invalid action type: %s (must be navigate, open_url, copy, or send_message)", a.Type)
	}

	return result, nil
}

func (t *suggestActionsTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Title string `json:"title"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return suggestActionsName
	}
	if title := truncateHuman(a.Title); title != "" {
		return title
	}
	return "Suggest actions"
}
