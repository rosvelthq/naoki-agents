// Package memoryprofile serves how the signed-in person wants to be spoken
// to (/v1/me/memory...). Auth tier like /v1/me/avatar: owner-only, no
// X-Organization-Id; every call is bound to the caller's own account.
package memoryprofile

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
)

type Handler struct {
	memory interfaces.UserMemoryService
}

func NewHandler(svc interfaces.UserMemoryService) *Handler {
	return &Handler{memory: svc}
}

// profileFields maps the JSON field names to the profile keys.
var profileFields = map[string]memory.ProfileKey{
	"technicalLevel": memory.KeyTechnicalLevel,
	"details":        memory.KeyDetails,
	"address":        memory.KeyAddress,
	"language":       memory.KeyLanguage,
	"length":         memory.KeyLength,
}

type profileDTO struct {
	TechnicalLevel *string `json:"technicalLevel"`
	Details        *string `json:"details"`
	Address        *string `json:"address"`
	Language       *string `json:"language"`
	Length         *string `json:"length"`
}

type noteDTO struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	Origin    string    `json:"origin"`
	CreatedAt time.Time `json:"createdAt"`
}

type memoryResponse struct {
	Profile profileDTO `json:"profile"`
	Notes   []noteDTO  `json:"notes"`
}

type addNoteRequest struct {
	Body string `json:"body"`
}

// Get is GET /v1/me/memory.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	accountID, ok := account(w, r)
	if !ok {
		return
	}
	got, err := h.memory.Get(r.Context(), accountID)
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toMemoryResponse(got))
}

// PutProfile is PUT /v1/me/memory/profile: any subset of the profile; null
// clears a field. Answers with the whole memory, as GET does.
func (h *Handler) PutProfile(w http.ResponseWriter, r *http.Request) {
	accountID, ok := account(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if err := httputil.DecodeBody(r, &raw); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	changes := make(map[memory.ProfileKey]*string, len(raw))
	for field, value := range raw {
		key, known := profileFields[field]
		if !known {
			httputil.WriteError(w, http.StatusBadRequest, "unknown profile field: "+field)
			return
		}
		if string(value) == "null" {
			changes[key] = nil
			continue
		}
		var v string
		if err := json.Unmarshal(value, &v); err != nil {
			httputil.WriteError(w, http.StatusBadRequest, field+" must be a string or null")
			return
		}
		changes[key] = &v
	}
	got, err := h.memory.PutProfile(r.Context(), accountID, changes, memory.UserOriginUser)
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toMemoryResponse(got))
}

// AddNote is POST /v1/me/memory/notes.
func (h *Handler) AddNote(w http.ResponseWriter, r *http.Request) {
	accountID, ok := account(w, r)
	if !ok {
		return
	}
	var req addNoteRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	note, err := h.memory.AddNote(r.Context(), accountID, req.Body, memory.UserOriginUser)
	if err != nil {
		writeError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toNoteDTO(note))
}

// DeleteNote is DELETE /v1/me/memory/notes/{noteId}; someone else's note is
// 404.
func (h *Handler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	accountID, ok := account(w, r)
	if !ok {
		return
	}
	if err := h.memory.DeleteNote(r.Context(), accountID, r.PathValue("noteId")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func account(w http.ResponseWriter, r *http.Request) (string, bool) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return "", false
	}
	return acct.ID, true
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, memory.ErrNoteNotFound):
		httputil.WriteError(w, http.StatusNotFound, "note not found")
	case errors.Is(err, memory.ErrLimitReached):
		httputil.WriteError(w, http.StatusConflict, "there are already 10 notes; remove one first")
	case errors.Is(err, memory.ErrSensitive):
		httputil.WriteError(w, http.StatusUnprocessableEntity, "the text looks like it contains a secret")
	case errors.Is(err, memory.ErrInvalid):
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		usecasehttperr.WriteUseCaseError(w, err, "memory profile")
	}
}

func toMemoryResponse(m interfaces.UserMemory) memoryResponse {
	p := m.Profile
	resp := memoryResponse{
		Profile: profileDTO{
			TechnicalLevel: nullable(p.TechnicalLevel),
			Details:        nullable(p.Details),
			Address:        nullable(p.Address),
			Language:       nullable(p.Language),
			Length:         nullable(p.Length),
		},
		Notes: make([]noteDTO, 0, len(m.Notes)),
	}
	for _, n := range m.Notes {
		resp.Notes = append(resp.Notes, toNoteDTO(n))
	}
	return resp
}

func toNoteDTO(n memory.UserNote) noteDTO {
	return noteDTO{ID: n.ID, Body: n.Body, Origin: string(n.Origin), CreatedAt: n.CreatedAt}
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
