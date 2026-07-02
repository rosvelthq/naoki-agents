package images

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	uploadimage "naokiagents/service/core/application/usecases/media/resources/images/upload"
	"naokiagents/service/infrastructure/di"
)

// maxUploadBytes is the outer parse ceiling for a multipart upload. The
// domain enforces the real per-owner limit (≤20 MiB); this sits just
// above it to protect the parser from oversized bodies.
const maxUploadBytes = 25 << 20

func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	file, header, err := httputil.DecodeMultipartFile(r, "file", maxUploadBytes)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer file.Close()

	var uploadedBy string
	if acct, ok := authctx.AccountFromContext(r.Context()); ok {
		uploadedBy = acct.ID
	}

	uc := di.Resolve[*uploadimage.UseCase](scope)
	resp, err := uc.Execute(r.Context(), uploadimage.Command{
		OwnerKind:   r.FormValue("owner_kind"),
		OwnerID:     r.FormValue("owner_id"),
		ContentType: header.Header.Get("Content-Type"),
		Size:        header.Size,
		Data:        file,
		UploadedBy:  uploadedBy,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, UploadResponse{
		ID:          resp.ID,
		Bucket:      resp.Bucket,
		ObjectPath:  resp.ObjectPath,
		ContentType: resp.ContentType,
		Size:        resp.Size,
	})
}
