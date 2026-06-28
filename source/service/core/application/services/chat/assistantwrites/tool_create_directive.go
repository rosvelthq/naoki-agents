package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	domorganization "naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

const createDirectiveName = "naoki_create_directive"

type createDirectiveTool struct {
	toolBinding
}

func directiveKindEnum() []any {
	return []any{
		string(domorganization.DirectiveCommand),
		string(domorganization.DirectiveConvention),
		string(domorganization.DirectiveRule),
		string(domorganization.DirectiveWorkflow),
		string(domorganization.DirectiveGuide),
	}
}

func (t *createDirectiveTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createDirectiveName,
		Description: "Create an organization directive (a reusable instruction injected into agent prompts). kind and content are required. Optionally scope it to specific projects or agents.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Directive name."},
				"description": {Type: definition.SchemaString, Description: "Short description."},
				"content":     {Type: definition.SchemaString, Description: "The directive text injected into prompts."},
				"kind": {
					Type:        definition.SchemaString,
					Description: "One of COMMAND, CONVENTION, RULE, WORKFLOW, GUIDE.",
					Enum:        directiveKindEnum(),
				},
				"projects": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "Optional project UUIDs to scope this directive to. Empty means all projects.",
				},
				"agents": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "Optional agent UUIDs to scope this directive to. Empty means all agents.",
				},
			},
			Required:             []string{"name", "content", "kind"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createDirectiveTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Content     string   `json:"content"`
			Kind        string   `json:"kind"`
			Projects    []string `json:"projects"`
			Agents      []string `json:"agents"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.Content == "" || a.Kind == "" {
			return toolFeedback("%s: `name`, `content` and `kind` are required", createDirectiveName)
		}
		resp, err := t.svc.deps.CreateDirective.Execute(ctx, createdirective.Command{
			OrganizationID: t.orgID,
			Name:           a.Name,
			Description:    a.Description,
			Content:        a.Content,
			Kind:           domorganization.DirectiveKind(strings.ToUpper(strings.TrimSpace(a.Kind))),
			Rel:            domorganization.DirectiveRel{Projects: a.Projects, Agents: a.Agents},
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Created directive %s (%q), kind %s.", resp.Directive.ID, resp.Directive.Name, resp.Directive.Kind), nil
	})
}

func (t *createDirectiveTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createDirectiveName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createDirectiveName
}
