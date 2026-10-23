package sessionagent

import (
	"context"
	"strings"
	"sync"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// keepState hands the finished turn to the state keeper, which updates the
// session's state in the background: this returns at once and cannot fail
// the turn.
func (s *service) keepState(ctx context.Context, req interfaces.SessionAgentTurnRequest, stopReason, finalMessage, persistNote string, calls []interfaces.SessionStateToolCall) {
	if s.stateKeeper == nil || req.Ticket == nil {
		return
	}
	orgID := req.OrgID
	if orgID == "" {
		orgID = req.Ticket.OrganizationID
	}
	s.stateKeeper.Keep(ctx, interfaces.SessionStateTurn{
		OrganizationID: orgID,
		ProjectID:      req.ProjectID,
		TicketID:       req.Ticket.ID,
		ThreadID:       req.ThreadID,
		TurnID:         req.TurnID,
		AccountID:      req.AccountID,
		Model:          req.Model,
		StopReason:     stopReason,
		UserMessage:    lastUserMessage(req.History),
		FinalMessage:   finalMessage,
		ToolCalls:      calls,
		PersistNote:    persistNote,
	})
}

// lastUserMessage is the text of the newest user message the turn started
// from: what the person asked this turn.
func lastUserMessage(history []output.LLMMessage) string {
	for i := len(history) - 1; i >= 0; i-- {
		msg := history[i]
		if msg.Role != output.LLMRoleUser {
			continue
		}
		if text := strings.TrimSpace(msg.Content); text != "" {
			return text
		}
		var parts []string
		for _, part := range msg.ContentParts {
			if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
				parts = append(parts, part.Text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return ""
}

// toolCallLog records the turn's calls; the loop may report them from more
// than one goroutine.
type toolCallLog struct {
	mu    sync.Mutex
	calls []interfaces.SessionStateToolCall
}

func (l *toolCallLog) add(name, preview string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, interfaces.SessionStateToolCall{Name: name, Preview: preview})
}

func (l *toolCallLog) list() []interfaces.SessionStateToolCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]interfaces.SessionStateToolCall(nil), l.calls...)
}
