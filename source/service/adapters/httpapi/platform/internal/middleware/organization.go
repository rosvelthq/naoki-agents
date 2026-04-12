package middleware

import (
	"net/http"
	"regexp"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/ports/output"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Organization returns middleware that validates the X-Organization-Id header.
// It verifies the header is a valid UUID and that the authenticated account
// belongs to the specified organization.
func Organization(orgs output.OrganizationRepository) func(http.Handler) http.Handler {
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

			ctx := authctx.WithOrganizationID(r.Context(), orgID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
