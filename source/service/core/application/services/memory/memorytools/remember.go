// Package memorytools are the memory tools of the assistant and the session
// agent: naoki_remember_preference (how to talk to this person),
// memory_search / memory_read over the session's scope, and
// naoki_propose_directive. Each tool is bound when it is built to the account
// or session scope it may touch; the model never chooses whose memory it is.
package memorytools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

const RememberName = "naoki_remember_preference"

// Remember is naoki_remember_preference: one profile field or one free note,
// stored with origin AGENT for the account it was built for.
type Remember struct {
	svc       interfaces.UserMemoryService
	accountID string
}

var _ agentloopsvc.Tool = (*Remember)(nil)

func NewRemember(svc interfaces.UserMemoryService, accountID string) *Remember {
	return &Remember{svc: svc, accountID: accountID}
}

func (*Remember) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: RememberName,
		Description: "Save how this person wants to be spoken to. First propose the change in one line with naoki_ask_user (kind=confirm); " +
			"call this only after they say yes. Give either key and value, or note.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"key": {
					Type:        definition.SchemaString,
					Description: "Profile field to set.",
					Enum:        []any{"technical_level", "details", "address", "language", "length"},
				},
				"value": {
					Type: definition.SchemaString,
					Description: "technical_level: NON_TECHNICAL|MIXED|TECHNICAL; details: OUTCOME_ONLY|WITH_DETAILS; " +
						"address: INFORMAL|FORMAL; language: a code such as es or en; length: SHORT|DETAILED.",
				},
				"note": {
					Type:        definition.SchemaString,
					Description: "A free preference in the person's words, at most 200 characters.",
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *Remember) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Key   string `json:"key"`
		Value string `json:"value"`
		Note  string `json:"note"`
	}
	if err := json.Unmarshal(call.Arguments, &a); err != nil {
		return text(fmt.Sprintf("invalid arguments: %v", err)), nil
	}
	hasField := a.Key != "" || a.Value != ""
	hasNote := strings.TrimSpace(a.Note) != ""
	switch {
	case hasField && hasNote:
		return text("give either key and value, or note, not both"), nil
	case hasNote:
		_, err := t.svc.AddNote(ctx, t.accountID, a.Note, memory.UserOriginAgent)
		return rememberResult(err), nil
	case a.Key == "" || strings.TrimSpace(a.Value) == "":
		return text("key and value are required (or a note)"), nil
	}
	value := a.Value
	changes := map[memory.ProfileKey]*string{memory.ProfileKey(a.Key): &value}
	_, err := t.svc.PutProfile(ctx, t.accountID, changes, memory.UserOriginAgent)
	return rememberResult(err), nil
}

func (*Remember) ToHumanString(output.LLMToolCall) string {
	return "Remember a communication preference"
}

func rememberResult(err error) agentloopsvc.ToolOutput {
	switch {
	case err == nil:
		return text("preference saved")
	case errors.Is(err, memory.ErrLimitReached):
		return text(fmt.Sprintf("not saved: this person already has %d notes; they can remove one in their profile", memory.FreeUserNotesMax))
	case errors.Is(err, memory.ErrSensitive):
		return text("not saved: it looks like it contains a secret")
	case errors.Is(err, memory.ErrInvalid):
		return text("not saved: " + err.Error())
	default:
		return text("memory is unavailable right now; the preference was not saved")
	}
}

func text(s string) agentloopsvc.ToolOutput {
	return agentloopsvc.ToolOutput{Content: s}
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
