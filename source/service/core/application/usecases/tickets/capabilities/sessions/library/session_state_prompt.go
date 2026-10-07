package library

import (
	"context"
	"strings"
	"unicode/utf8"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/services/conversations"
)

// MaxSessionStateBytes bounds the "Where this session stands" block, header
// included: it rides on every turn.
const MaxSessionStateBytes = 1024

const sessionStateHeader = "## Where this session stands\n"

const sessionStateFooter = "(Kept by the platform after each turn. When it disagrees with the conversation, the conversation is newer.)"

// SessionStatePrompt renders the session's latest state for the turn prompt:
// the summary first, then pending work, decisions, dead ends and what is
// done, each line only while it fits in MaxSessionStateBytes. Empty without
// a state.
func SessionStatePrompt(s *conversations.StateView) string {
	if s == nil || strings.TrimSpace(s.Summary) == "" {
		return ""
	}
	budget := MaxSessionStateBytes - len(sessionStateHeader) - len(sessionStateFooter) - 1
	var b strings.Builder
	b.WriteString(sessionStateHeader)
	summary := cutBytes(strings.TrimSpace(s.Summary), budget-1)
	b.WriteString(summary)
	b.WriteByte('\n')
	budget -= len(summary) + 1
	for _, line := range []struct {
		label string
		items []string
	}{
		{"Pending", s.Pending},
		{"Decisions", s.Decisions},
		{"Tried and failed", s.TriedFailed},
		{"Done", s.Done},
	} {
		if len(line.items) == 0 {
			continue
		}
		text := line.label + ": " + strings.Join(line.items, "; ") + "\n"
		if len(text) > budget {
			continue
		}
		b.WriteString(text)
		budget -= len(text)
	}
	b.WriteString(sessionStateFooter)
	return b.String()
}

// cutBytes shortens s to at most n bytes on a rune boundary.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const ellipsis = "…"
	cut := n - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + ellipsis
}

// SessionStateBlock is the latest state of the session's CHAT thread as a
// prompt block, with its leading blank line. A failed read is logged and the
// turn goes on without it.
func (r Runtime) SessionStateBlock(ctx context.Context, orgID, threadID string) string {
	if r.Conversations == nil || orgID == "" || threadID == "" {
		return ""
	}
	rows, err := r.Conversations.LatestEvents(ctx, conversations.LatestEvents{
		OrganizationID: orgID, ThreadIDs: []string{threadID}, Kind: conversations.EventState,
	})
	if err != nil {
		r.logStateError(err)
		return ""
	}
	row, ok := rows[threadID]
	if !ok {
		return ""
	}
	var view conversations.EventView
	if err := row.Payload.DecodeView(&view); err != nil {
		r.logStateError(err)
		return ""
	}
	if view.Kind != conversations.EventState {
		return ""
	}
	if block := SessionStatePrompt(view.State); block != "" {
		return "\n\n" + block
	}
	return ""
}

func (r Runtime) logStateError(err error) {
	if r.Logger != nil {
		r.Logger.Log(domainlog.NewWarn("session: state unavailable", domainlog.Field("error", err.Error())))
	}
}
