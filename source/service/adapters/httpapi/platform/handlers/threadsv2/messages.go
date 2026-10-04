package threadsv2

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/application/interfaces"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

type pageQuery struct {
	limit  int
	before int64
	after  int64
}

// ListMessages serves GET /v2/threads/{threadId}/messages?limit=&before=&after=.
//
//   - no cursor: the newest limit rows;
//   - before=P: the newest limit rows strictly before position P (the page
//     above the one the client has);
//   - after=P: the rows after position P (catching up after a disconnect).
//
// Pages are always oldest first. before and after together are a 400.
func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "GET /v2/threads/{threadId}/messages")
	pq, msg := parsePageQuery(r)
	if msg != "" {
		httputil.WriteError(w, http.StatusBadRequest, msg)
		return
	}
	thread, ok := h.authorize(w, r)
	if !ok {
		return
	}

	var (
		rows    []conversations.Message
		hasMore bool
	)
	if pq.after > 0 {
		page, err := h.conv.List(r.Context(), conversations.List{
			OrganizationID: thread.OrganizationID,
			ThreadID:       thread.ID,
			AfterPosition:  pq.after,
			Limit:          pq.limit,
		})
		if err != nil {
			internalError(w, "list messages", err)
			return
		}
		rows, hasMore = page.Messages, page.Next != 0
	} else {
		// One row more than asked tells whether older rows exist.
		window, err := h.conv.Tail(r.Context(), conversations.Tail{
			OrganizationID: thread.OrganizationID,
			ThreadID:       thread.ID,
			MaxRows:        pq.limit + 1,
			BeforePosition: pq.before,
		})
		if err != nil {
			internalError(w, "tail messages", err)
			return
		}
		if len(window) > pq.limit {
			window, hasMore = window[len(window)-pq.limit:], true
		}
		rows = window
	}

	attachments := h.attachments(r, rows)
	out := MessagesResponse{Messages: make([]MessageDTO, 0, len(rows)), HasMore: hasMore}
	for _, m := range rows {
		dto := toMessageDTO(m)
		dto.Attachments = attachments[m.ID]
		out.Messages = append(out.Messages, dto)
	}
	out.Authors = h.authors(r, rows)
	httputil.WriteJSON(w, http.StatusOK, out)
}

// authors names the page's human authors. Best effort: without it the app
// falls back to a generic label, never to someone else's name.
func (h *Handler) authors(r *http.Request, rows []conversations.Message) map[string]AuthorInfoDTO {
	if h.accounts == nil {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, m := range rows {
		if m.Type == conversations.TypeUser && m.AccountID != nil && *m.AccountID != "" && !seen[*m.AccountID] {
			seen[*m.AccountID] = true
			ids = append(ids, *m.AccountID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	emails, err := h.accounts.GetEmailsByAccountIDs(r.Context(), ids)
	if err != nil {
		h.log.Log(domainlog.NewWarn("threadsv2: resolve authors failed", domainlog.Fields("err", err.Error())))
		return nil
	}
	out := make(map[string]AuthorInfoDTO, len(emails))
	for _, id := range ids {
		if email, ok := emails[id]; ok && email != "" {
			out[id] = AuthorInfoDTO{Email: email}
		}
	}
	return out
}

// attachments looks up the files of the page's user rows, as /v1 does: best
// effort, so a storage hiccup costs the previews, not the transcript.
func (h *Handler) attachments(r *http.Request, rows []conversations.Message) map[string][]AttachmentDTO {
	var ids []string
	for _, m := range rows {
		if m.Type == conversations.TypeUser {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return nil
	}
	svc, err := di.Get[interfaces.MessageAttachmentsService](scope)
	if err != nil || svc == nil {
		return nil
	}
	listed, err := svc.ListForMessages(r.Context(), ids)
	if err != nil {
		h.log.Log(domainlog.NewWarn("threadsv2: list attachments failed", domainlog.Fields("err", err.Error())))
		return nil
	}
	out := make(map[string][]AttachmentDTO, len(listed))
	for id, items := range listed {
		dtos := make([]AttachmentDTO, len(items))
		for i, a := range items {
			dtos[i] = AttachmentDTO{ObjectID: a.ObjectID, ContentType: a.ContentType, Purpose: a.Purpose, SignedURL: a.SignedURL}
		}
		out[id] = dtos
	}
	return out
}

// parsePageQuery reads limit (default 50, capped at 200) and the cursor. It
// returns a message for the 400 when the query is malformed.
func parsePageQuery(r *http.Request) (pageQuery, string) {
	q := r.URL.Query()
	pq := pageQuery{limit: defaultLimit}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return pageQuery{}, "limit must be a positive integer"
		}
		pq.limit = min(n, maxLimit)
	}
	var msg string
	if pq.before, msg = position(q.Get("before"), "before"); msg != "" {
		return pageQuery{}, msg
	}
	if pq.after, msg = position(q.Get("after"), "after"); msg != "" {
		return pageQuery{}, msg
	}
	if pq.before > 0 && pq.after > 0 {
		return pageQuery{}, "before and after are mutually exclusive"
	}
	return pq, ""
}

func position(raw, name string) (int64, string) {
	if raw == "" {
		return 0, ""
	}
	p, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || p < 1 {
		return 0, name + " must be a positive position"
	}
	return p, ""
}
