package threadsv2

import (
	"context"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/services/conversations"
)

// pendingAskPage and pendingAskScanRows bound the backwards search for an
// unanswered ask. An ask ends its turn, so a pending one sits at the tail; an
// ask older than the last pendingAskScanRows rows is not reported.
const (
	pendingAskPage     = 200
	pendingAskScanRows = 1000
)

// GetThread serves GET /v2/threads/{threadId}: the thread, its derived state
// and the ask waiting for an answer, if any. It replaces the client's three
// heuristics for "is the agent asking me something".
func (h *Handler) GetThread(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "GET /v2/threads/{threadId}")
	thread, ok := h.authorize(w, r)
	if !ok {
		return
	}
	q := conversations.GetThread{OrganizationID: thread.OrganizationID, ThreadID: thread.ID}
	state, err := h.conv.ThreadState(r.Context(), q)
	if err != nil {
		internalError(w, "thread state", err)
		return
	}
	ask, err := h.pendingAsk(r.Context(), q, thread.Type)
	if err != nil {
		internalError(w, "pending ask", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, ThreadResponse{
		Thread:     toThreadDTO(thread),
		State:      StateDTO{Mode: state.Mode, AgentID: state.AgentID, RunningTurnID: state.RunningTurnID},
		PendingAsk: ask,
	})
}

// pendingAsk finds the newest published assistant row with an interactive
// call and reports its first call that no later tool result answers. Only
// that row counts: an older ask is superseded by a newer one.
//
// It walks the history backwards. A tool result answers the call with its id
// in the nearest preceding assistant row that has one (call ids repeat across
// a thread), so the results seen so far are kept as unmatched until an older
// assistant row claims them. The assistant chat has no human tool result: the
// user answers by writing, so there a newer user row answers any ask.
func (h *Handler) pendingAsk(ctx context.Context, q conversations.GetThread, typ conversations.ThreadType) (*PendingAskDTO, error) {
	unmatched := map[string]int{}
	var before int64
	for scanned := 0; scanned < pendingAskScanRows; {
		rows, err := h.conv.Tail(ctx, conversations.Tail{
			OrganizationID: q.OrganizationID,
			ThreadID:       q.ThreadID,
			MaxRows:        pendingAskPage,
			BeforePosition: before,
		})
		if err != nil {
			return nil, err
		}
		for i := len(rows) - 1; i >= 0; i-- {
			m := rows[i]
			switch m.Type {
			case conversations.TypeUser:
				if typ == conversations.ThreadAssistant {
					return nil, nil
				}
			case conversations.TypeToolResult:
				if m.ToolCallID != nil {
					unmatched[*m.ToolCallID]++
				}
			case conversations.TypeAssistant:
				var view conversations.AssistantView
				if err := m.Payload.DecodeView(&view); err != nil {
					continue
				}
				asks := false
				for _, call := range view.Calls {
					if call.Interaction == nil {
						continue
					}
					asks = true
					if unmatched[call.ID] == 0 {
						return &PendingAskDTO{MessageID: m.ID, CallID: call.ID, Interaction: call.Interaction}, nil
					}
				}
				if asks {
					return nil, nil
				}
				for _, call := range view.Calls {
					if unmatched[call.ID] > 0 {
						unmatched[call.ID]--
					}
				}
			}
		}
		scanned += len(rows)
		if len(rows) < pendingAskPage || rows[0].Position == nil {
			return nil, nil
		}
		before = *rows[0].Position
	}
	return nil, nil
}
