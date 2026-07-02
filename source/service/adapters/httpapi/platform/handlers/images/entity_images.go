package images

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	clearentityimage "naokiagents/service/core/application/usecases/media/resources/images/clearentityimage"
	getentityimage "naokiagents/service/core/application/usecases/media/resources/images/getentityimage"
	setentityimage "naokiagents/service/core/application/usecases/media/resources/images/setentityimage"
	"naokiagents/service/core/domain/image"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// --- User avatar (per org membership) ---

func (h *Handler) PutAvatar(w http.ResponseWriter, r *http.Request) {
	scope, acct, ok := h.scopeAndAccount(w, r)
	if !ok {
		return
	}
	h.putEntityImage(scope, w, r, string(image.OwnerUserAvatar), acct)
}

func (h *Handler) GetAvatar(w http.ResponseWriter, r *http.Request) {
	scope, acct, ok := h.scopeAndAccount(w, r)
	if !ok {
		return
	}
	h.getEntityImage(scope, w, r, string(image.OwnerUserAvatar), acct)
}

func (h *Handler) DeleteAvatar(w http.ResponseWriter, r *http.Request) {
	scope, acct, ok := h.scopeAndAccount(w, r)
	if !ok {
		return
	}
	h.clearEntityImage(scope, w, r, string(image.OwnerUserAvatar), acct)
}

// --- Organization logo (the current org) ---

func (h *Handler) PutLogo(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.putEntityImage(scope, w, r, string(image.OwnerOrgLogo), orgID(scope))
}

func (h *Handler) GetLogo(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.getEntityImage(scope, w, r, string(image.OwnerOrgLogo), orgID(scope))
}

func (h *Handler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.clearEntityImage(scope, w, r, string(image.OwnerOrgLogo), orgID(scope))
}

// --- Agent image ---

func (h *Handler) PutAgentImage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.putEntityImage(scope, w, r, string(image.OwnerAgentImage), r.PathValue("agentId"))
}

func (h *Handler) GetAgentImage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.getEntityImage(scope, w, r, string(image.OwnerAgentImage), r.PathValue("agentId"))
}

func (h *Handler) DeleteAgentImage(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	h.clearEntityImage(scope, w, r, string(image.OwnerAgentImage), r.PathValue("agentId"))
}

// --- shared plumbing ---

func (h *Handler) scopeAndAccount(w http.ResponseWriter, r *http.Request) (*di.Scope, string, bool) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return nil, "", false
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "authentication required")
		return nil, "", false
	}
	return scope, acct.ID, true
}

func orgID(scope *di.Scope) string {
	return di.Resolve[input.CurrentOrganization](scope).ID()
}

func (h *Handler) putEntityImage(scope *di.Scope, w http.ResponseWriter, r *http.Request, kind, ownerID string) {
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

	uc := di.Resolve[*setentityimage.UseCase](scope)
	resp, err := uc.Execute(r.Context(), setentityimage.Command{
		Kind:        kind,
		OwnerID:     ownerID,
		ContentType: header.Header.Get("Content-Type"),
		Size:        header.Size,
		Data:        file,
		UploadedBy:  uploadedBy,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, EntityImageResponse{ImageID: resp.ImageID, ObjectPath: resp.ObjectPath})
}

func (h *Handler) getEntityImage(scope *di.Scope, w http.ResponseWriter, r *http.Request, kind, ownerID string) {
	uc := di.Resolve[*getentityimage.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getentityimage.Command{Kind: kind, OwnerID: ownerID})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, EntitySignedURLResponse{
		ImageID:   resp.ImageID,
		URL:       resp.URL,
		ExpiresAt: resp.ExpiresAt,
	})
}

func (h *Handler) clearEntityImage(scope *di.Scope, w http.ResponseWriter, r *http.Request, kind, ownerID string) {
	uc := di.Resolve[*clearentityimage.UseCase](scope)
	if _, err := uc.Execute(r.Context(), clearentityimage.Command{Kind: kind, OwnerID: ownerID}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
