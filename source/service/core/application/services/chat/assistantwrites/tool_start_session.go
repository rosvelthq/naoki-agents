package assistantwrites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const (
	startSessionName    = "naoki_start_session"
	maxSessionNameRunes = 200
)

type startSessionTool struct {
	toolBinding
}

func (t *startSessionTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        startSessionName,
		Description: "Create an interactive session in a project with the user's request ready in its composer. This does not send the request or start a turn.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id": {Type: definition.SchemaString, Description: "Project UUID."},
				"name": {
					Type:        definition.SchemaString,
					MaxLength:   definition.Ptr(maxSessionNameRunes),
					Description: "Session name.",
				},
				"prompt": {
					Type:        definition.SchemaString,
					MaxLength:   definition.Ptr(maxSessionDraftRunes),
					Description: "The request this session should work on. It is prefilled but not sent.",
				},
			},
			Required:             []string{"project_id", "name", "prompt"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *startSessionTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args struct {
			ProjectID string `json:"project_id"`
			Name      string `json:"name"`
			Prompt    string `json:"prompt"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return toolFeedback("%v", err)
		}
		args.ProjectID = strings.TrimSpace(args.ProjectID)
		args.Name = strings.TrimSpace(args.Name)
		args.Prompt = strings.TrimSpace(args.Prompt)
		switch {
		case args.ProjectID == "":
			return toolFeedback("%s: missing required `project_id` argument", startSessionName)
		case args.Name == "":
			return toolFeedback("%s: missing required `name` argument", startSessionName)
		case utf8.RuneCountInString(args.Name) > maxSessionNameRunes:
			return toolFeedback("%s: name is longer than %d characters", startSessionName, maxSessionNameRunes)
		case args.Prompt == "":
			return toolFeedback("%s: missing required `prompt` argument", startSessionName)
		case utf8.RuneCountInString(args.Prompt) > maxSessionDraftRunes:
			return toolFeedback("%s: prompt is longer than %d characters", startSessionName, maxSessionDraftRunes)
		}

		if err := t.svc.deps.Permissions.CanInProject(ctx, t.accountID, args.ProjectID, "session", "create"); err != nil {
			switch {
			case errors.Is(err, output.ErrForbidden):
				return toolFeedback("%s: this account is not allowed to create sessions in that project", startSessionName)
			case errors.Is(err, output.ErrProjectNotFound):
				return toolFeedback("%s: project not found or not allowed", startSessionName)
			default:
				return "", err
			}
		}

		created, err := t.svc.deps.CreateSession.Execute(ctx, StartSessionCommand{
			AccountID:   t.accountID,
			ProjectID:   args.ProjectID,
			Name:        args.Name,
			Description: args.Prompt,
		})
		if err != nil {
			return "", err
		}
		t.recordSpawn(context.WithoutCancel(ctx), created.ID, "session", created.Name)

		message := fmt.Sprintf("Created session %s (%q). Offer the person a button to open it; the request is prefilled there.", created.ID, created.Name)
		payload, err := json.Marshal(actionButtonsPayload{
			Card:    actionButtonsCard,
			Message: message,
			Actions: []actionButton{{
				Label:  "Open session",
				Kind:   actionKindNavigate,
				Target: &actionTarget{Kind: targetSession, TicketID: created.ID},
				Draft:  args.Prompt,
			}},
		})
		if err != nil {
			return "", err
		}
		return string(payload), nil
	})
}

func (t *startSessionTool) ToHumanString(call output.LLMToolCall) string {
	var args struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &args); err != nil {
		return startSessionName
	}
	if name := truncateHuman(args.Name); name != "" {
		return name
	}
	return startSessionName
}
