package middleware

import (
	"net/http"
	"regexp"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	dominvite "naokiagents/service/core/domain/invite"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Organization validates X-Organization-Id and sets the request scope once.
func Organization(orgs output.OrganizationRepository, container *di.Container) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			orgID := r.Header.Get("X-Organization-Id")
			if orgID == "" {
				httputil.WriteError(w, http.StatusBadRequest, "missing X-Organization-Id header")
				return
			}

			if !uuidPattern.MatchString(orgID) {
				httputil.WriteError(w, http.StatusBadRequest, "invalid X-Organization-Id format")
				return
			}

			acct, ok := authctx.AccountFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
				return
			}

			member, err := orgs.IsMember(r.Context(), acct.ID, orgID)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to verify organization membership")
				return
			}
			if !member {
				httputil.WriteError(w, http.StatusForbidden, "account does not belong to this organization")
				return
			}

			org, err := orgs.GetByID(r.Context(), orgID)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to load organization")
				return
			}
			if org == nil {
				httputil.WriteError(w, http.StatusNotFound, "organization not found")
				return
			}

			s := container.NewScope()
			di.Resolve[input.ScopeContext](s).SetOrganizationID(orgID)
			ctx, err := requestscope.Set(r.Context(), s)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to bind organization context")
				return
			}
			ctx = currentorganization.WithContextOrganizationID(ctx, orgID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// InviteOrganization resolves the organization from an invite token and sets the request scope once.
func InviteOrganization(orgs output.OrganizationRepository, container *di.Container) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := r.PathValue("token")
			orgID, err := orgs.GetOrganizationIDByToken(r.Context(), token)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to resolve invitation")
				return
			}
			if orgID == "" {
				usecasehttperr.WriteUseCaseError(w, dominvite.ErrNotFound, "invitation")
				return
			}

			s := container.NewScope()
			di.Resolve[input.ScopeContext](s).SetOrganizationID(orgID)
			ctx, err := requestscope.Set(r.Context(), s)
			if err != nil {
				httputil.WriteError(w, http.StatusInternalServerError, "failed to bind organization context")
				return
			}
			ctx = currentorganization.WithContextOrganizationID(ctx, orgID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
