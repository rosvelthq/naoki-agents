package llmmodels

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/list"
	resetmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/reset"
	updatemodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/update"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/input"
)

type Handler struct {
	list   *listmodels.UseCase
	update *updatemodels.UseCase
	reset  *resetmodels.UseCase
}

func NewHandler(list *listmodels.UseCase, update *updatemodels.UseCase, reset *resetmodels.UseCase) *Handler {
	return &Handler{list: list, update: update, reset: reset}
}

type modelDTO struct {
	ID             string `json:"id"`
	Provider       string `json:"provider,omitempty"`
	Model          string `json:"model,omitempty"`
	DisplayName    string `json:"display_name"`
	Enabled        bool   `json:"enabled"`
	Available      bool   `json:"available"`
	SupportsVision bool   `json:"supports_vision,omitempty"`
}

type catalogDTO struct {
	Customized bool              `json:"customized"`
	Models     []modelDTO        `json:"models"`
	Defaults   map[string]string `json:"defaults"`
}

type updateRequest struct {
	Models   []modelDTO        `json:"models"`
	Defaults map[string]string `json:"defaults"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	resp, err := h.list.Execute(r.Context(), listmodels.Command{OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list LLM models")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(resp.Catalog))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	var body updateRequest
	if err := httputil.DecodeBody(r, &body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	policy := llmmodelpolicy.Policy{Defaults: map[llmmodelpolicy.Purpose]string{}}
	for _, m := range body.Models {
		policy.Models = append(policy.Models, llmmodelpolicy.Model{ID: m.ID, DisplayName: m.DisplayName, Enabled: m.Enabled})
	}
	for purpose, model := range body.Defaults {
		policy.Defaults[llmmodelpolicy.Purpose(purpose)] = model
	}
	resp, err := h.update.Execute(r.Context(), updatemodels.Command{OrganizationID: input.OrganizationIDFromContext(r.Context()), Policy: policy})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update LLM models")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(resp.Catalog))
}

func (h *Handler) Reset(w http.ResponseWriter, r *http.Request) {
	resp, err := h.reset.Execute(r.Context(), resetmodels.Command{OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "reset LLM models")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(resp.Catalog))
}

func toDTO(c llmmodelpolicy.Catalog) catalogDTO {
	out := catalogDTO{Customized: c.Customized, Models: make([]modelDTO, len(c.Models)), Defaults: map[string]string{}}
	for i, m := range c.Models {
		out.Models[i] = modelDTO{ID: m.ID, Provider: m.Provider, Model: m.Model, DisplayName: m.DisplayName, Enabled: m.Enabled, Available: m.Available, SupportsVision: m.SupportsVision}
	}
	for purpose, model := range c.Defaults {
		out.Defaults[string(purpose)] = model
	}
	return out
}
