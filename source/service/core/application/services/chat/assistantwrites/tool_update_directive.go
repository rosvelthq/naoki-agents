package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	domorganization "naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

const updateDirectiveName = "naoki_update_directive"

type updateDirectiveTool struct {
	toolBinding
}

func (t *updateDirectiveTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        updateDirectiveName,
		Description: "Update an organization directive. Only provided fields change.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"directive_id": {Type: definition.SchemaString, Description: "Directive UUID."},
				"name":         {Type: definition.SchemaString, Description: "New name."},
				"description":  {Type: definition.SchemaString, Description: "New description."},
				"content":      {Type: definition.SchemaString, Description: "New content."},
				"kind": {
					Type:        definition.SchemaString,
					Description: "One of COMMAND, CONVENTION, RULE, WORKFLOW, GUIDE.",
					Enum:        directiveKindEnum(),
				},
			},
			Required:             []string{"directive_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *updateDirectiveTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			DirectiveID string  `json:"directive_id"`
			Name        *string `json:"name"`
			Description *string `json:"description"`
			Content     *string `json:"content"`
			Kind        *string `json:"kind"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.DirectiveID == "" {
			return toolFeedback("%s: missing required `directive_id` argument", updateDirectiveName)
		}
		var kind *domorganization.DirectiveKind
		if a.Kind != nil {
			k := domorganization.DirectiveKind(strings.ToUpper(strings.TrimSpace(*a.Kind)))
			kind = &k
		}
		resp, err := t.svc.deps.UpdateDirective.Execute(ctx, updatedirective.Command{
			OrganizationID: t.orgID,
			DirectiveID:    a.DirectiveID,
			Name:           a.Name,
			Description:    a.Description,
			Content:        a.Content,
			Kind:           kind,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated directive %s (%q), kind %s.", resp.Directive.ID, resp.Directive.Name, resp.Directive.Kind), nil
	})
}

func (t *updateDirectiveTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		DirectiveID string `json:"directive_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return updateDirectiveName
	}
	if id := truncateHuman(a.DirectiveID); id != "" {
		return id
	}
	return updateDirectiveName
}
