package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getsettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	updatesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	"naokiagents/service/core/ports/input"
)

type runtimeSettingsDTO struct {
	PreviewTTLMinutes *int `json:"preview_ttl_minutes"`
}

func (h *Handler) GetRuntimeSettings(w http.ResponseWriter, r *http.Request) {
	if h.getRuntimeSettings == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "organization runtime settings are unavailable")
		return
	}
	resp, err := h.getRuntimeSettings.Execute(r.Context(), getsettings.Command{
		OrganizationID: input.OrganizationIDFromContext(r.Context()),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get organization runtime settings")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, runtimeSettingsDTO{PreviewTTLMinutes: resp.PreviewTTLMinutes})
}

func (h *Handler) UpdateRuntimeSettings(w http.ResponseWriter, r *http.Request) {
	if h.updateRuntimeSettings == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "organization runtime settings are unavailable")
		return
	}
	var body runtimeSettingsDTO
	if err := httputil.DecodeBody(r, &body); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.updateRuntimeSettings.Execute(r.Context(), updatesettings.Command{
		OrganizationID: input.OrganizationIDFromContext(r.Context()), PreviewTTLMinutes: body.PreviewTTLMinutes,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update organization runtime settings")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, runtimeSettingsDTO{PreviewTTLMinutes: resp.PreviewTTLMinutes})
}
