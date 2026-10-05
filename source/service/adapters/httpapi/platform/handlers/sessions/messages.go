package sessions

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/askuser"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	getUC := di.MustGet[*getsession.UseCase](scope)
	tickets := di.MustGet[output.TicketRepository](scope)
	sessionState := di.MustGet[output.SessionStateRepository](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	ticketID := r.PathValue("ticketId")
	sess, err := getUC.Execute(r.Context(), getsession.Command{
		AccountID: accountID,
		TicketID:  ticketID,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if sess.ChatThreadID == "" {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": []MessageDTO{}, "total": 0})
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	limit := normalizeSessionChatLimit(0)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = normalizeSessionChatLimit(n)
		}
	}
	// ListMessages is oldest-first. A bare chat refresh (offset=0) must show the
	// newest page — not the context-window head — or clearStream drops the live
	// reply once the thread outgrows the page size. PrepareHistory is untouched.
	rows, total, err := tickets.ListMessages(r.Context(), sess.ChatThreadID, offset, limit)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	// Rematerialize the newest window when needed. One reconcile pass covers
	// total drift between the discovery fetch and the window fetch (SSE persist
	// racing with refreshMessages) so we do not re-drop the live reply.
	fetchAt := offset
	for range 2 {
		want, refetch := chatListNeedsRefetch(offset, limit, total, fetchAt)
		if !refetch {
			break
		}
		rows, total, err = tickets.ListMessages(r.Context(), sess.ChatThreadID, want, limit)
		if err != nil {
			writeSessionError(w, err)
			return
		}
		fetchAt = want
	}
	if hidden, herr := sessionlib.HiddenInboundMessageIDs(r.Context(), sessionState, ticketID); herr == nil && len(hidden) > 0 {
		skip := make(map[string]struct{}, len(hidden))
		for _, id := range hidden {
			skip[id] = struct{}{}
		}
		filtered := rows[:0]
		for _, m := range rows {
			if _, hide := skip[m.ID]; hide {
				continue
			}
			filtered = append(filtered, m)
		}
		rows = filtered
		if n := len(skip); n > 0 {
			if total > n {
				total -= n
			} else {
				total = 0
			}
		}
	}
	var attByMsg map[string][]MessageAttachmentDTO
	if atts, err := di.Get[interfaces.MessageAttachmentsService](scope); err == nil && atts != nil && len(rows) > 0 {
		ids := make([]string, len(rows))
		for i, m := range rows {
			ids[i] = m.ID
		}
		if listed, lerr := atts.ListForMessages(r.Context(), ids); lerr == nil {
			attByMsg = make(map[string][]MessageAttachmentDTO, len(listed))
			for msgID, items := range listed {
				out := make([]MessageAttachmentDTO, len(items))
				for i, a := range items {
					out[i] = MessageAttachmentDTO{
						ObjectID:    a.ObjectID,
						ContentType: a.ContentType,
						Purpose:     a.Purpose,
						SignedURL:   a.SignedURL,
					}
				}
				attByMsg[msgID] = out
			}
		}
	}
	items := make([]MessageDTO, 0, len(rows))
	for _, m := range rows {
		kind := string(m.Kind)
		if kind == "" {
			kind = string(ticket.MessageKindProse)
		}
		dto := MessageDTO{
			ID:          m.ID,
			AccountID:   m.AccountID,
			Author:      string(m.Author),
			Message:     m.Message,
			Kind:        kind,
			ToolCallID:  m.ToolCallID,
			ToolName:    m.ToolName,
			CreatedAt:   m.CreatedAt,
			PublishedAt: m.PublishedAt,
		}
		for _, tc := range m.ToolCalls {
			preview := tc.HumanPreview
			if preview == "" {
				preview = tc.Name
			}
			call := MessageToolCallDTO{
				ID:           tc.ToolCallID,
				Name:         tc.Name,
				HumanPreview: preview,
				Position:     tc.Position,
			}
			if inter := askuser.ParseInteraction(tc.Name, tc.Arguments); inter != nil {
				call.Interaction = &MessageInteractionDTO{
					Kind:        inter.Kind,
					Question:    inter.Question,
					Options:     inter.Options,
					AllowCustom: inter.AllowCustom,
				}
			}
			dto.ToolCalls = append(dto.ToolCalls, call)
		}
		if attByMsg != nil {
			dto.Attachments = attByMsg[m.ID]
		}
		items = append(items, dto)
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}
