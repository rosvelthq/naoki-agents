package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	"naokiagents/service/core/ports/output"
)

const deleteDirectiveName = "naoki_delete_directive"

type deleteDirectiveTool struct {
	toolBinding
}

func (t *deleteDirectiveTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        deleteDirectiveName,
		Description: "Delete an organization directive. Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"directive_id": {Type: definition.SchemaString, Description: "Directive UUID."},
				"confirm":      {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"directive_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteDirectiveTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			DirectiveID string `json:"directive_id"`
			Confirm     bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.DirectiveID == "" {
			return toolFeedback("%s: missing required `directive_id` argument", deleteDirectiveName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting directive %s", a.DirectiveID)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteDirective.Execute(ctx, deletedirective.Command{
			OrganizationID: t.orgID,
			DirectiveID:    a.DirectiveID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted directive %s.", a.DirectiveID), nil
	})
}

func (t *deleteDirectiveTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		DirectiveID string `json:"directive_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteDirectiveName
	}
	if id := truncateHuman(a.DirectiveID); id != "" {
		return id
	}
	return deleteDirectiveName
}
