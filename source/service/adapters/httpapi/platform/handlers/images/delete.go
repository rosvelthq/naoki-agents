package images

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*deleteimage.UseCase](scope)
	if _, err := uc.Execute(r.Context(), deleteimage.Command{ImageID: r.PathValue("imageId")}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
