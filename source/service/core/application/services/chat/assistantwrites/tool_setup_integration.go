package assistantwrites

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const setupIntegrationName = "naoki_setup_integration"

type setupIntegrationTool struct {
	toolBinding
}

func (t *setupIntegrationTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: setupIntegrationName,
		Description: "Set up a third-party integration (e.g. Stripe, SendGrid, Twilio, OpenAI) that needs API keys or environment variables. FIRST use web_search to find, from the provider's official docs, the exact environment variable names the integration requires and where the user gets each value; THEN call this tool with that list. It hands a small form to the UI where the user fills in the values and chooses whether to save them to the whole project or only to the current task (session/ticket) for testing. This ends your turn so the user can fill it in. Never invent variable names — base them on real docs. Never ask the user for secret values in chat and never echo secret values back; the form collects them securely. Do not tell the user you are opening a canvas or form; in plain language say the integration needs some keys and they can add them next.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name": {
					Type:        definition.SchemaString,
					Description: "The integration / provider name shown to the user (e.g. \"Stripe\").",
				},
				"docs_url": {
					Type:        definition.SchemaString,
					Description: "Optional link to the provider's official API-keys / setup docs, so the user can find where to obtain each value.",
				},
				"variables": {
					Type:        definition.SchemaArray,
					Description: "The environment variables this integration requires, discovered from the provider's official docs via web_search.",
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"name":        {Type: definition.SchemaString, Description: "Exact env var name, e.g. STRIPE_SECRET_KEY."},
							"description": {Type: definition.SchemaString, Description: "Short note on what it is and where to get it."},
							"required":    {Type: definition.SchemaBoolean, Description: "Whether the integration cannot work without it. Defaults to true."},
						},
						Required:             []string{"name"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
			},
			Required:             []string{"name", "variables"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *setupIntegrationTool) Execute(_ context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Name     string `json:"name"`
		DocsURL  string `json:"docs_url"`
		Variables []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Required    *bool  `json:"required"`
		} `json:"variables"`
	}
	_ = decodeArgs(call.Arguments, &a)

	if strings.TrimSpace(a.Name) == "" {
		return agentloopsvc.ToolOutput{Content: setupIntegrationName + ": `name` is required."}, nil
	}

	type varDTO struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Required    bool   `json:"required"`
	}
	vars := make([]varDTO, 0, len(a.Variables))
	for _, v := range a.Variables {
		if strings.TrimSpace(v.Name) == "" {
			continue
		}
		required := true
		if v.Required != nil {
			required = *v.Required
		}
		vars = append(vars, varDTO{Name: v.Name, Description: v.Description, Required: required})
	}
	if len(vars) == 0 {
		return agentloopsvc.ToolOutput{Content: setupIntegrationName + ": provide at least one environment variable (discover the real names from the provider's docs with web_search first)."}, nil
	}

	payload, _ := json.Marshal(map[string]any{
		"card":      "integration_setup",
		"name":      a.Name,
		"docs_url":  a.DocsURL,
		"variables": vars,
	})
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *setupIntegrationTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return setupIntegrationName
	}
	if name := strings.TrimSpace(a.Name); name != "" {
		return name
	}
	return setupIntegrationName
}
