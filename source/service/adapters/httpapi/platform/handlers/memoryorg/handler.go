// Package memoryorg serves an organization's memory to the people who manage
// it (/v1/memory/...): list and curate notes, approve or reject the
// directives agents propose. Org tier: the organization comes from the
// X-Organization-Id middleware and permissions are checked at the route
// (memory:read, memory:write; approve also directives:create). A note of
// another org is always 404, never 403, so its existence does not leak.
package memoryorg

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	domainuuid "naokiagents/service/core/domain/uuid"
	"naokiagents/service/core/ports/input"
)

// Handler holds the service directly: memory is a singleton bound to no
// request scope, and orgID travels as an argument to every call.
type Handler struct {
	memory interfaces.OrgMemoryService
}

func NewHandler(svc interfaces.OrgMemoryService) *Handler {
	return &Handler{memory: svc}
}

// List is GET /v1/memory/notes: one page of 50, newest first.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter := memory.OrgNoteFilter{
		Status:       memory.NoteStatus(q.Get("status")),
		Kind:         memory.NoteKind(q.Get("kind")),
		ProjectID:    q.Get("projectId"),
		RepositoryID: q.Get("repositoryId"),
		// One more than a page tells whether there is a next one.
		Limit: memory.OrgNotesPageMax + 1,
	}
	if filter.Status == "" {
		filter.Status = memory.NoteActive
	}
	if !validStatus(filter.Status) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if !validKind(filter.Kind) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid kind")
		return
	}
	if !optionalUUID(filter.ProjectID) || !optionalUUID(filter.RepositoryID) {
		httputil.WriteError(w, http.StatusBadRequest, "projectId and repositoryId must be uuids")
		return
	}
	if c := q.Get("cursor"); c != "" {
		at, id, err := decodeCursor(c)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		filter.Before, filter.BeforeID = &at, id
	}

	rows, err := h.memory.List(r.Context(), orgID, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	resp := listResponse{Notes: make([]noteDTO, 0, len(rows))}
	if len(rows) > memory.OrgNotesPageMax {
		rows = rows[:memory.OrgNotesPageMax]
		last := rows[len(rows)-1].Note
		next := encodeCursor(last.CreatedAt, last.ID)
		resp.NextCursor = &next
	}
	for _, v := range rows {
		resp.Notes = append(resp.Notes, toNoteDTO(v))
	}
	httputil.WriteJSON(w, http.StatusOK, resp)
}

// Patch is PATCH /v1/memory/notes/{noteId}.
func (h *Handler) Patch(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	var req patchRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	v, err := h.memory.Patch(r.Context(), orgID, r.PathValue("noteId"), interfaces.NoteEdit{Title: req.Title, Body: req.Body})
	writeNote(w, v, err)
}

// Archive is POST /v1/memory/notes/{noteId}/archive.
func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	v, err := h.memory.Archive(r.Context(), orgID, r.PathValue("noteId"))
	writeNote(w, v, err)
}

// Restore is POST /v1/memory/notes/{noteId}/restore.
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	v, err := h.memory.Restore(r.Context(), orgID, r.PathValue("noteId"))
	writeNote(w, v, err)
}

// Delete is DELETE /v1/memory/notes/{noteId}: gone at once.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	if err := h.memory.Delete(r.Context(), orgID, r.PathValue("noteId")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Approve is POST /v1/memory/proposals/{noteId}/approve. The body, with an
// optional edited name and content, may be empty.
func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	var req approveRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	directiveID, v, err := h.memory.Approve(r.Context(), orgID, acct.ID, r.PathValue("noteId"),
		interfaces.ProposalEdit{Name: req.Name, Content: req.Content})
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, approveResponse{DirectiveID: directiveID, Note: toNoteDTO(*v)})
}

// Reject is POST /v1/memory/proposals/{noteId}/reject.
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organization(w, r)
	if !ok {
		return
	}
	v, err := h.memory.Reject(r.Context(), orgID, r.PathValue("noteId"))
	writeNote(w, v, err)
}

// organization reads the org the Organization middleware bound to the
// request (after checking the caller's membership).
func organization(w http.ResponseWriter, r *http.Request) (string, bool) {
	orgID := input.OrganizationIDFromContext(r.Context())
	if orgID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "missing organization")
		return "", false
	}
	return orgID, true
}

func writeNote(w http.ResponseWriter, v *memory.OrgNoteView, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toNoteDTO(*v))
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, memory.ErrNoteNotFound):
		httputil.WriteError(w, http.StatusNotFound, "memory note not found")
	case errors.Is(err, memory.ErrConflict):
		httputil.WriteError(w, http.StatusConflict, "the note's current state does not allow this")
	case errors.Is(err, memory.ErrDuplicateNote):
		httputil.WriteError(w, http.StatusConflict, "another note already says the same")
	case errors.Is(err, memory.ErrActiveMapExists):
		httputil.WriteError(w, http.StatusConflict, "the repository already has an active map")
	case errors.Is(err, memory.ErrSensitive):
		httputil.WriteError(w, http.StatusUnprocessableEntity, "the text looks like it contains a secret")
	case errors.Is(err, memory.ErrInvalid):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		// Directive creation errors (name taken → 409, validation → 400) and
		// anything unexpected (500).
		usecasehttperr.WriteUseCaseError(w, err, "memory")
	}
}

func validStatus(s memory.NoteStatus) bool {
	switch s {
	case memory.NoteActive, memory.NoteArchived, memory.NoteProposed, memory.NoteRejected:
		return true
	}
	return false
}

func validKind(k memory.NoteKind) bool {
	switch k {
	case "", memory.NoteLesson, memory.NoteFact, memory.NoteMap, memory.NoteDirectiveProposal:
		return true
	}
	return false
}

func optionalUUID(s string) bool {
	return s == "" || domainuuid.IsValid(s)
}
