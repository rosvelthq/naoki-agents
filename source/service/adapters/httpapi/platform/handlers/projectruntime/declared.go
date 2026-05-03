package projectruntime

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	declared "naokiagents/service/core/application/usecases/projects/declared_requirements"
)

func (h *Handler) DeclaredRequirements(w http.ResponseWriter, r *http.Request) {
	if h.declaredRequirements == nil {
		httputil.WriteError(w, http.StatusServiceUnavailable, "declared_requirements not configured")
		return
	}
	resp, err := h.declaredRequirements.Execute(r.Context(), declared.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      r.PathValue("projectId"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	envs := make([]DeclaredEnvDTO, len(resp.Envs))
	for i, e := range resp.Envs {
		envs[i] = DeclaredEnvDTO{Name: e.Name, Default: e.Default, DeclaredBy: e.DeclaredBy}
	}
	secrets := make([]DeclaredSecretDTO, len(resp.Secrets))
	for i, s := range resp.Secrets {
		secrets[i] = DeclaredSecretDTO{Name: s.Name, Reference: s.Reference, DeclaredBy: s.DeclaredBy}
	}
	httputil.WriteJSON(w, http.StatusOK, DeclaredRequirementsResponse{
		Envs:              envs,
		Secrets:           secrets,
		ConfiguredEnvs:    nullToEmpty(resp.ConfiguredEnvs),
		ConfiguredSecrets: nullToEmpty(resp.ConfiguredSecrets),
		MissingEnvs:       nullToEmpty(resp.MissingEnvs),
		MissingSecrets:    nullToEmpty(resp.MissingSecrets),
	})
}

func nullToEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
