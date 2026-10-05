package threadsv2

import (
	"context"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/application/library/pendingask"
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

func (h *Handler) pendingAsk(ctx context.Context, q conversations.GetThread, typ conversations.ThreadType) (*PendingAskDTO, error) {
	var history []conversations.Message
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
		history = append(rows, history...)
		scanned += len(rows)
		if len(rows) == 0 || len(rows) < pendingAskPage || rows[0].Position == nil {
			break
		}
		before = *rows[0].Position
	}
	ask, ok := pendingask.Find(history, typ)
	if !ok {
		return nil, nil
	}
	return &PendingAskDTO{MessageID: ask.MessageID, CallID: ask.ToolCallID, Interaction: ask.Interaction}, nil
}
