package tickets

import (
	"encoding/json"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/list"
	upsertactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/upsert"
	"naokiagents/service/infrastructure/di"
)

type ActionBindingDTO struct {
	ActionKind     string `json:"actionKind"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Trigger        string `json:"trigger"`
	Enabled        bool   `json:"enabled"`
	DefaultEnabled bool   `json:"defaultEnabled"`
	Bound           bool   `json:"bound"`
}

func (h *Handler) ListActionBindings(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	resp, err := di.MustGet[*listactionbindings.UseCase](scope).Execute(r.Context(), listactionbindings.Command{
		ProjectID: r.PathValue("projectId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list action bindings")
		return
	}

	items := make([]ActionBindingDTO, len(resp.Items))
	for i, it := range resp.Items {
		items[i] = ActionBindingDTO{
			ActionKind:     it.ActionKind,
			Title:          it.Title,
			Description:    it.Description,
			Trigger:        it.Trigger,
			Enabled:        it.Enabled,
			DefaultEnabled: it.DefaultEnabled,
			Bound:           it.Bound,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

type upsertActionBindingRequest struct {
	Enabled bool `json:"enabled"`
}

func (h *Handler) UpsertActionBinding(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	var req upsertActionBindingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	resp, err := di.MustGet[*upsertactionbindings.UseCase](scope).Execute(r.Context(), upsertactionbindings.Command{
		ProjectID:  r.PathValue("projectId"),
		ActionKind: r.PathValue("actionKind"),
		Enabled:    req.Enabled,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "upsert action binding")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"actionKind": resp.ActionKind,
		"enabled":    resp.Enabled,
	})
}
