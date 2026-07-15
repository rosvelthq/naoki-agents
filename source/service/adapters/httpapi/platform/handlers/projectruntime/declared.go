package projectruntime

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	declared "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) DeclaredRequirements(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	svc := di.MustGet[declared.Service](scope)
	org := di.MustGet[input.CurrentOrganization](scope)
	resp, err := svc.AggregateDeclared(r.Context(), org.ID(), r.PathValue("projectId"), r.URL.Query().Get("ticket_id"))
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	envs := make([]DeclaredEnvDTO, len(resp.Envs))
	for i, e := range resp.Envs {
		envs[i] = DeclaredEnvDTO{Name: e.Name, Default: e.Default, DeclaredBy: e.DeclaredBy}
	}

	httputil.WriteJSON(w, http.StatusOK, DeclaredRequirementsResponse{
		Envs:              envs,
		ConfiguredEnvs:    resp.ConfiguredEnvs,
		ConfiguredSecrets: resp.ConfiguredSecrets,
		MissingEnvs:       resp.MissingEnvs,
	})
}
