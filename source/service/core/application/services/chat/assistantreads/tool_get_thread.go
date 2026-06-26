package assistantreads

import (
	"context"
	"encoding/json"
	"errors"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const getThreadName = "naoki_get_thread"

type getThreadTool struct {
	toolBinding
}

func (t *getThreadTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        getThreadName,
		Description: "Read messages from a ticket thread. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"thread_id": {Type: definition.SchemaString, Description: "Thread UUID."},
				"message_limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(50.0),
					Default: 30,
				},
			},
			Required:             []string{"thread_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *getThreadTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ThreadID     string `json:"thread_id"`
			MessageLimit int    `json:"message_limit"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ThreadID == "" {
			return toolFeedback("%s: missing required `thread_id` argument", getThreadName)
		}
		scope := t.scope()
		detail, err := ticketcontext.GetThread(ctx, t.svc.loaders(), scope, a.ThreadID, a.MessageLimit)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		_, projectID, err := ticketcontext.ResolveTicket(ctx, t.svc.loaders(), scope, detail.Thread.TicketID)
		if err != nil {
			if errors.Is(err, ticketcontext.ErrInaccessible) {
				return ticketcontext.InaccessibleMessage, nil
			}
			return "", err
		}
		return ticketcontext.FormatThreadDetail(detail, scope, projectID), nil
	})
}

func (t *getThreadTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		ThreadID string `json:"thread_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return getThreadName
	}
	if id := truncateHuman(a.ThreadID); id != "" {
		return id
	}
	return getThreadName
}
