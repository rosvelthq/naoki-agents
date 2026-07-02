package images

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getsignedurl "naokiagents/service/core/application/usecases/media/resources/images/getsignedurl"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetSignedURL(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*getsignedurl.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getsignedurl.Command{ImageID: r.PathValue("imageId")})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, SignedURLResponse{URL: resp.URL, ExpiresAt: resp.ExpiresAt})
}
