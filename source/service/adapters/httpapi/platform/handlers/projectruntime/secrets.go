package projectruntime

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	secretsdelete "naokiagents/service/core/application/usecases/projects/resources/secrets/delete"
	secretslist "naokiagents/service/core/application/usecases/projects/resources/secrets/list"
	secretsupsert "naokiagents/service/core/application/usecases/projects/resources/secrets/upsert"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListSecrets(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*secretslist.UseCase](scope)
	resp, err := uc.Execute(r.Context(), secretslist.Command{
		ProjectID: r.PathValue("projectId"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	out := make([]SecretDTO, len(resp.Secrets))
	for i, s := range resp.Secrets {
		out[i] = SecretDTO{
			Name:      s.Name,
			Reference: s.Reference,
			KeyID:     s.KeyID,
			CreatedAt: s.CreatedAt,
			RotatedAt: s.RotatedAt,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, SecretsResponse{Secrets: out})
}

func (h *Handler) UpsertSecret(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*secretsupsert.UseCase](scope)

	var req UpsertSecretRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), secretsupsert.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
		Reference: req.Reference,
		Value:     req.Value,
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, UpsertSecretResponse{
		Name:      resp.Name,
		Reference: resp.Reference,
	})
}

func (h *Handler) DeleteSecret(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*secretsdelete.UseCase](scope)
	if _, err := uc.Execute(r.Context(), secretsdelete.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
