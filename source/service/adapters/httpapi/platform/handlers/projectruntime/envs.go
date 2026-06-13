package projectruntime

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	envsdelete "naokiagents/service/core/application/usecases/projects/resources/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/resources/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/resources/envs/upsert"
)

func (h *Handler) ListEnvs(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listEnvs.Execute(r.Context(), envslist.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      r.PathValue("projectId"),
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
	var req UpsertEnvRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.upsertEnv.Execute(r.Context(), envsupsert.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      r.PathValue("projectId"),
		Name:           r.PathValue("name"),
		Value:          req.Value,
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, EnvDTO{Name: resp.Name, Value: resp.Value})
}

func (h *Handler) DeleteEnv(w http.ResponseWriter, r *http.Request) {
	if _, err := h.deleteEnv.Execute(r.Context(), envsdelete.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      r.PathValue("projectId"),
		Name:           r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
