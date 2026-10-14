package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/currentorganization"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const maxHumanLen = 120

// runVirtual runs a write tool body and wraps the resulting message into a
// truncated ToolOutput. A returned error is fatal to the run; recoverable
// validation problems should be returned as feedback strings via toolFeedback.
func runVirtual(ctx context.Context, call output.LLMToolCall, fn func(context.Context, json.RawMessage) (string, error)) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	content, err := fn(ctx, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return agentloopsvc.ToolOutput{Content: naokihost.TruncateOutput(content)}, nil
}

func decodeArgs(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func toolFeedback(format string, args ...any) (string, error) {
	return fmt.Sprintf(format, args...), nil
}

func truncateHuman(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxHumanLen {
		return s
	}
	return s[:maxHumanLen-1] + "…"
}

func (b toolBinding) recordSpawn(ctx context.Context, ticketID, kind, name string) {
	if b.threadID == "" || b.scope != nil {
		return
	}
	orgID := b.svc.deps.OrganizationID
	if orgID == "" {
		orgID = currentorganization.IDFromContext(ctx)
	}
	_, err := b.svc.deps.Conversations.AppendSpawned(ctx, conversations.AppendSpawned{
		OrganizationID: orgID,
		ThreadID:       b.threadID,
		TicketID:       ticketID,
		TicketKind:     kind,
		Name:           name,
	})
	if err == nil {
		return
	}
	b.svc.deps.Log.Log(domainlog.NewWarn("assistant writes: spawned trace unavailable",
		domainlog.Fields("thread_id", b.threadID, "ticket_id", ticketID, "ticket_kind", kind, "error", err.Error())))
}

// confirmGate enforces an explicit confirmation handshake for destructive
// operations. The model must pass `confirm: true` in the tool arguments, which
// it should only do after the user has explicitly agreed in the conversation.
// When confirm is false it returns a human-facing message (and ok=false) so the
// caller can short-circuit without performing the mutation.
func confirmGate(confirm bool, action string) (msg string, ok bool) {
	if confirm {
		return "", true
	}
	return fmt.Sprintf(
		"Confirmation required before %s. Ask the user to confirm, then call this tool again with \"confirm\": true. Do not set confirm without an explicit user go-ahead.",
		action,
	), false
}

// confirmProperty is the shared schema fragment for the confirm flag on
// destructive tools.
const confirmDescription = "Set to true only after the user has explicitly confirmed this destructive action in the conversation."
