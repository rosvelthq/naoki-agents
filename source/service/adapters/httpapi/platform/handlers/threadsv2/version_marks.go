package threadsv2

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

type versionMarkRequest struct {
	Name     *string
	Favorite bool
}

func (r *versionMarkRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(fields) != 2 {
		return errors.New("name and favorite are required")
	}
	name, ok := fields["name"]
	if !ok {
		return errors.New("name is required")
	}
	favorite, ok := fields["favorite"]
	if !ok {
		return errors.New("favorite is required")
	}
	if !bytes.Equal(bytes.TrimSpace(name), []byte("null")) {
		var value string
		if err := json.Unmarshal(name, &value); err != nil {
			return err
		}
		r.Name = &value
	}
	if err := json.Unmarshal(favorite, &r.Favorite); err != nil {
		return err
	}
	return nil
}

type VersionMarkDTO struct {
	TurnID    string     `json:"turnId"`
	Name      *string    `json:"name"`
	Favorite  bool       `json:"favorite"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

type VersionMarksResponse struct {
	Marks []VersionMarkDTO `json:"marks"`
}

// ListVersionMarks serves GET /v2/threads/{threadId}/version-marks.
func (h *Handler) ListVersionMarks(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "GET /v2/threads/{threadId}/version-marks")
	thread, ok := h.authorize(w, r)
	if !ok {
		return
	}
	if thread.Type != conversations.ThreadChat || thread.TicketID == nil {
		threadNotFound(w)
		return
	}
	_, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	uc, err := di.Get[*versionmarks.UseCase](scope)
	if err != nil {
		internalError(w, "resolve version marks", err)
		return
	}
	marks, err := uc.List(r.Context(), versionmarks.ListCommand{OrganizationID: thread.OrganizationID, ThreadID: thread.ID})
	if err != nil {
		internalError(w, "list version marks", err)
		return
	}
	response := VersionMarksResponse{Marks: make([]VersionMarkDTO, 0, len(marks))}
	for _, mark := range marks {
		response.Marks = append(response.Marks, versionMarkDTO(mark))
	}
	httputil.WriteJSON(w, http.StatusOK, response)
}

// SetVersionMark serves PUT /v2/threads/{threadId}/version-marks/{turnId}.
func (h *Handler) SetVersionMark(w http.ResponseWriter, r *http.Request) {
	h.logRequest(r, "PUT /v2/threads/{threadId}/version-marks/{turnId}")
	thread, ok := h.authorizeWrite(w, r)
	if !ok {
		return
	}
	if thread.Type != conversations.ThreadChat || thread.TicketID == nil {
		threadNotFound(w)
		return
	}
	turnID := r.PathValue("turnId")
	if !isUUID(turnID) {
		httputil.WriteError(w, http.StatusNotFound, "turn not found")
		return
	}
	var req versionMarkRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	accountID, scope, ok := writeContext(w, r)
	if !ok {
		return
	}
	uc, err := di.Get[*versionmarks.UseCase](scope)
	if err != nil {
		internalError(w, "resolve version marks", err)
		return
	}
	mark, err := uc.Set(r.Context(), versionmarks.SetCommand{
		OrganizationID: thread.OrganizationID, ThreadID: thread.ID, TicketID: *thread.TicketID,
		TurnID: turnID, Name: req.Name, Favorite: req.Favorite, UpdatedBy: accountID,
	})
	if err != nil {
		writeVersionMarkError(w, err)
		return
	}
	if mark == nil {
		httputil.WriteJSON(w, http.StatusOK, VersionMarkDTO{TurnID: turnID, Favorite: false})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, versionMarkDTO(*mark))
}

func versionMarkDTO(mark conversations.VersionMark) VersionMarkDTO {
	updatedAt := mark.UpdatedAt
	return VersionMarkDTO{TurnID: mark.TurnID, Name: mark.Name, Favorite: mark.Favorite, UpdatedAt: &updatedAt}
}

func writeVersionMarkError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, versionmarks.ErrNameTooLong):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, conversations.ErrNotFound), errors.Is(err, rewindsession.ErrTurnNotFinished), errors.Is(err, rewindsession.ErrTurnNotInLineage):
		httputil.WriteError(w, http.StatusNotFound, "turn not found")
	default:
		internalError(w, "set version mark", err)
	}
}
