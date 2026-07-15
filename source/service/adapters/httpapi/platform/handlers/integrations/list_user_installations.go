package integrations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	list "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/infrastructure/di"
)

// ListUserInstallations surfaces the installations visible to the user via
// their GitHub OAuth token. It is NOT a list of Naoki's global catalog —
// only the installations GitHub itself says this user can see.
func (h *Handler) ListUserInstallations(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*list.UseCase](scope)

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	resp, err := uc.Execute(r.Context(), list.Command{UserID: acct.ID})
	if err != nil {
		if errors.Is(err, list.ErrNoIdentity) {
			httputil.WriteError(w, http.StatusForbidden, "connect GitHub first")
			return
		}
		httputil.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	out := ListUserInstallationsResponse{
		Installations: make([]UserInstallationDTO, 0, len(resp.Installations)),
	}
	for _, i := range resp.Installations {
		out.Installations = append(out.Installations, UserInstallationDTO{
			ExternalID:   i.ExternalID,
			AccountID:    i.AccountID,
			AccountLogin: i.AccountLogin,
			AccountType:  string(i.AccountType),
			Status:       string(i.Status),
		})
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}

// ListInstallationRepositories returns the repos visible to the user under
// a specific installation. Path param `installationId` is the provider-native
// id (string), deliberately not Naoki's row id — the client only ever sees
// external ids in the user-OAuth surface.
func (h *Handler) ListInstallationRepositories(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listforinstallation.UseCase](scope)

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	extID := r.PathValue("installationId")
	if extID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "installation id is required")
		return
	}

	resp, err := uc.Execute(r.Context(),
		listforinstallation.Command{UserID: acct.ID, ExternalInstallationID: extID})
	if err != nil {
		if errors.Is(err, listforinstallation.ErrNoIdentity) {
			httputil.WriteError(w, http.StatusForbidden, "connect GitHub first")
			return
		}
		httputil.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	out := ListInstallationRepositoriesResponse{
		Repositories: make([]InstallationRepoDTO, 0, len(resp.Repositories)),
	}
	for _, repo := range resp.Repositories {
		out.Repositories = append(out.Repositories, InstallationRepoDTO{
			RepoID:   repo.RepoID,
			FullName: repo.FullName,
			Private:  repo.Private,
			Admin:    repo.Admin,
		})
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}
