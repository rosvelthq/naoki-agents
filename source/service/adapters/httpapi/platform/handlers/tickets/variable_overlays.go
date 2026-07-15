package tickets

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	setrunmode "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setrunmode"
	setvaluetarget "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setvaluetarget"
	overlaysdelete "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/delete"
	overlayslist "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/list"
	overlaysupsert "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/upsert"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/infrastructure/di"
)

type VariableOverlayDTO struct {
	RepositoryID string `json:"repository_id"`
	Name         string `json:"name"`
	ValueTarget  string `json:"value_target"`
	Value        string `json:"value,omitempty"`
	Sensitive    bool   `json:"sensitive"`
	Reference    string `json:"reference,omitempty"`
}

type VariableOverlaysResponse struct {
	Overlays []VariableOverlayDTO `json:"overlays"`
}

type UpsertVariableOverlayRequest struct {
	Value       string `json:"value"`
	Sensitive   bool   `json:"sensitive"`
	ValueTarget string `json:"value_target"`
}

type RuntimeVarsRequest struct {
	ValueTarget *string `json:"value_target"`
	RunMode     *string `json:"run_mode"`
}

type RuntimeVarsResponse struct {
	TicketID    string `json:"ticket_id"`
	ValueTarget string `json:"value_target,omitempty"`
	RunMode     string `json:"run_mode,omitempty"`
}

func (h *Handler) ListVariableOverlays(w http.ResponseWriter, r *http.Request) {
	ticketID := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, ticketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.Resolve[*overlayslist.UseCase](scope)
	resp, err := uc.Execute(r.Context(), overlayslist.Command{TicketID: ticketID})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]VariableOverlayDTO, len(resp.Overlays))
	for i, o := range resp.Overlays {
		out[i] = VariableOverlayDTO{
			RepositoryID: o.RepositoryID,
			Name:         o.Name,
			ValueTarget:  o.ValueTarget,
			Value:        o.Value,
			Sensitive:    o.Sensitive,
			Reference:    o.Reference,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, VariableOverlaysResponse{Overlays: out})
}

func (h *Handler) UpsertVariableOverlay(w http.ResponseWriter, r *http.Request) {
	ticketID := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, ticketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	var req UpsertVariableOverlayRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	uc := di.Resolve[*overlaysupsert.UseCase](scope)
	resp, err := uc.Execute(r.Context(), overlaysupsert.Command{
		TicketID:     ticketID,
		RepositoryID: r.PathValue("repositoryId"),
		Name:         r.PathValue("name"),
		ValueTarget:  req.ValueTarget,
		Value:        req.Value,
		Sensitive:    req.Sensitive,
	})
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, variable.ErrSensitiveOneWay) {
			code = http.StatusConflict
		} else if errors.Is(err, variable.ErrRepositoryNotLinked) {
			code = http.StatusNotFound
		}
		httputil.WriteError(w, code, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, VariableOverlayDTO{
		RepositoryID: resp.RepositoryID,
		Name:         resp.Name,
		ValueTarget:  resp.ValueTarget,
		Value:        resp.Value,
		Sensitive:    resp.Sensitive,
	})
}

func (h *Handler) DeleteVariableOverlay(w http.ResponseWriter, r *http.Request) {
	ticketID := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, ticketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	target := r.URL.Query().Get("value_target")
	if target == "" {
		httputil.WriteError(w, http.StatusBadRequest, "value_target is required")
		return
	}
	if _, err := variable.ParseValueTarget(target); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	uc := di.Resolve[*overlaysdelete.UseCase](scope)
	if _, err := uc.Execute(r.Context(), overlaysdelete.Command{
		TicketID:     ticketID,
		RepositoryID: r.PathValue("repositoryId"),
		Name:         r.PathValue("name"),
		ValueTarget:  target,
	}); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) PatchRuntimeVars(w http.ResponseWriter, r *http.Request) {
	ticketID := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, ticketID)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	var req RuntimeVarsRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ValueTarget == nil && req.RunMode == nil {
		httputil.WriteError(w, http.StatusBadRequest, "value_target or run_mode required")
		return
	}
	out := RuntimeVarsResponse{TicketID: ticketID}
	if req.ValueTarget != nil {
		uc := di.Resolve[*setvaluetarget.UseCase](scope)
		resp, err := uc.Execute(r.Context(), setvaluetarget.Command{
			TicketID: ticketID, ValueTarget: *req.ValueTarget,
		})
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		out.ValueTarget = resp.ValueTarget
	}
	if req.RunMode != nil {
		uc := di.Resolve[*setrunmode.UseCase](scope)
		resp, err := uc.Execute(r.Context(), setrunmode.Command{
			TicketID: ticketID, RunMode: *req.RunMode,
		})
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		out.RunMode = resp.RunMode
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}
