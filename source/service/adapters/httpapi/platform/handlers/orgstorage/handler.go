// Package orgstorage serves the organization-scoped image endpoints: the org
// logo (/v1/organizations/logo) and agent avatars
// (/v1/agents/{agentId}/avatar). Both are org-scoped, so use cases are resolved
// per request from the DI scope; RBAC is enforced at the route layer.
package orgstorage

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/getavatar"
	removeagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/removeavatar"
	setagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/setavatar"
	getlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/getlogo"
	removelogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/removelogo"
	setlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/setlogo"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/infrastructure/di"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

type objectResponse struct {
	ObjectID  string `json:"objectId"`
	SignedURL string `json:"signedUrl,omitempty"`
}

type urlResponse struct {
	HasImage  bool   `json:"hasImage"`
	SignedURL string `json:"signedUrl,omitempty"`
}

// ── Organization logo ─────────────────────────────────────────────

func (h *Handler) PutLogo(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	data, ok := readImageBody(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*setlogo.UseCase](scope)
	resp, err := uc.Execute(r.Context(), setlogo.Command{
		ActorAccountID: acct.ID,
		ContentType:    r.Header.Get("Content-Type"),
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
	})
	if err != nil {
		writeStorageError(w, err, "set organization logo")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, objectResponse{ObjectID: resp.ObjectID, SignedURL: resp.SignedURL})
}

func (h *Handler) GetLogo(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*getlogo.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getlogo.Command{})
	if err != nil {
		writeStorageError(w, err, "get organization logo")
		return
	}
	if !resp.HasLogo {
		// "No logo" is a normal state, not an error: return 200 with
		// hasImage=false so clients don't log a spurious 404 on every poll.
		httputil.WriteJSON(w, http.StatusOK, urlResponse{HasImage: false})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, urlResponse{HasImage: true, SignedURL: resp.SignedURL})
}

func (h *Handler) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*removelogo.UseCase](scope)
	if _, err := uc.Execute(r.Context(), removelogo.Command{}); err != nil {
		writeStorageError(w, err, "remove organization logo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Agent avatar ──────────────────────────────────────────────────

func (h *Handler) PutAgentAvatar(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	data, ok := readImageBody(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*setagentavatar.UseCase](scope)
	resp, err := uc.Execute(r.Context(), setagentavatar.Command{
		ActorAccountID: acct.ID,
		AgentID:        r.PathValue("agentId"),
		ContentType:    r.Header.Get("Content-Type"),
		Size:           int64(len(data)),
		Content:        bytes.NewReader(data),
	})
	if err != nil {
		writeStorageError(w, err, "set agent avatar")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, objectResponse{ObjectID: resp.ObjectID, SignedURL: resp.SignedURL})
}

func (h *Handler) GetAgentAvatar(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*getagentavatar.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getagentavatar.Command{AgentID: r.PathValue("agentId")})
	if err != nil {
		writeStorageError(w, err, "get agent avatar")
		return
	}
	if !resp.HasAvatar {
		// "No avatar" is a normal state, not an error: return 200 with
		// hasImage=false so clients don't log a spurious 404 on every poll.
		httputil.WriteJSON(w, http.StatusOK, urlResponse{HasImage: false})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, urlResponse{HasImage: true, SignedURL: resp.SignedURL})
}

func (h *Handler) DeleteAgentAvatar(w http.ResponseWriter, r *http.Request) {
	scope, ok := scopeOf(w, r)
	if !ok {
		return
	}
	uc := di.MustGet[*removeagentavatar.UseCase](scope)
	if _, err := uc.Execute(r.Context(), removeagentavatar.Command{AgentID: r.PathValue("agentId")}); err != nil {
		writeStorageError(w, err, "remove agent avatar")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── helpers ───────────────────────────────────────────────────────

func scopeOf(w http.ResponseWriter, r *http.Request) (*di.Scope, bool) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return nil, false
	}
	return scope, true
}

func readImageBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	limited := http.MaxBytesReader(w, r.Body, storageobject.MaxImageSizeBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, "image exceeds maximum allowed size")
			return nil, false
		}
		httputil.WriteError(w, http.StatusBadRequest, "failed to read request body")
		return nil, false
	}
	return data, true
}

func writeStorageError(w http.ResponseWriter, err error, op string) {
	switch {
	case errors.Is(err, storageobject.ErrUnsupportedContentType):
		httputil.WriteError(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, storageobject.ErrTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, storageobject.ErrEmptyContent),
		errors.Is(err, storageobject.ErrUndecodableImage):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		usecasehttperr.WriteUseCaseError(w, err, op)
	}
}
