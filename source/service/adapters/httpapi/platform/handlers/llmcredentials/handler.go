package llmcredentials

import (
	"errors"
	"io"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/create"
	deletecredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/delete"
	listcredentials "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/list"
	verifycredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/verify"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/input"
)

type Handler struct {
	create *createcredential.UseCase
	list   *listcredentials.UseCase
	delete *deletecredential.UseCase
	verify *verifycredential.UseCase
}

func NewHandler(create *createcredential.UseCase, list *listcredentials.UseCase, delete *deletecredential.UseCase, verify *verifycredential.UseCase) *Handler {
	return &Handler{create: create, list: list, delete: delete, verify: verify}
}

type createRequest struct {
	Provider llmcredential.Provider `json:"provider"`
	Label    string                 `json:"label"`
	APIKey   string                 `json:"api_key"`
	BaseURL  string                 `json:"base_url"`
	Models   []string               `json:"models"`
}

type credentialDTO struct {
	ID         string                 `json:"id"`
	Provider   llmcredential.Provider `json:"provider"`
	Label      string                 `json:"label"`
	Last4      string                 `json:"last4"`
	BaseURL    string                 `json:"base_url,omitempty"`
	Models     []string               `json:"models,omitempty"`
	Status     llmcredential.Status   `json:"status"`
	VerifiedAt *time.Time             `json:"verified_at,omitempty"`
	LastError  string                 `json:"last_error,omitempty"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	resp, err := h.list.Execute(r.Context(), listcredentials.Command{OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list LLM credentials")
		return
	}
	out := make([]credentialDTO, len(resp.Credentials))
	for i := range resp.Credentials {
		out[i] = toDTO(resp.Credentials[i])
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"credentials": out})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var body createRequest
	if err := httputil.DecodeBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	account, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	resp, err := h.create.Execute(r.Context(), createcredential.Command{
		Provider: body.Provider, Label: body.Label, APIKey: body.APIKey, BaseURL: body.BaseURL, Models: body.Models, AccountID: account.ID,
		OrganizationID: input.OrganizationIDFromContext(r.Context()),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create LLM credential")
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toDTO(resp.Credential))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	_, err := h.delete.Execute(r.Context(), deletecredential.Command{ID: r.PathValue("id"), OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete LLM credential")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	resp, err := h.verify.Execute(r.Context(), verifycredential.Command{ID: r.PathValue("id"), OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "verify LLM credential")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(resp.Credential))
}

func toDTO(view llmcredential.View) credentialDTO {
	return credentialDTO{ID: view.ID, Provider: view.Provider, Label: view.Label, Last4: view.Last4,
		BaseURL: view.BaseURL, Models: view.Models, Status: view.Status, VerifiedAt: view.VerifiedAt, LastError: view.LastError,
		CreatedAt: view.CreatedAt, UpdatedAt: view.UpdatedAt}
}
