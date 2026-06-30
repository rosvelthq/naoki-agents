package projectruntime

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	envsdelete "naokiagents/service/core/application/usecases/projects/resources/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/resources/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/resources/envs/upsert"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListEnvs(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*envslist.UseCase](scope)
	resp, err := uc.Execute(r.Context(), envslist.Command{
		ProjectID: r.PathValue("projectId"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	out := make([]EnvDTO, len(resp.Envs))
	for i, e := range resp.Envs {
		out[i] = EnvDTO{Name: e.Name, Value: e.Value}
	}

	httputil.WriteJSON(w, http.StatusOK, EnvsResponse{Envs: out})
}

func (h *Handler) UpsertEnv(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*envsupsert.UseCase](scope)

	var req UpsertEnvRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), envsupsert.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
		Value:     req.Value,
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, EnvDTO{Name: resp.Name, Value: resp.Value})
}

func (h *Handler) DeleteEnv(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*envsdelete.UseCase](scope)
	if _, err := uc.Execute(r.Context(), envsdelete.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
