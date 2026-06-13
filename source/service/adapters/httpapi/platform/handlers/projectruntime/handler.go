// Package projectruntime serves the project-scoped runtime
// configuration endpoints — the env vars and secret references that
// back NAOKIFILE WORKFLOWS.RUNTIME resolution at job start. Values for
// envs are visible; values for secrets are not (the vault Resolve path
// is the only code path that exposes cleartext, and it is server-side
// only at job start).
package projectruntime

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	declared "naokiagents/service/core/application/services/projects"
	envsdelete "naokiagents/service/core/application/usecases/projects/resources/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/resources/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/resources/envs/upsert"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	secretsdelete "naokiagents/service/core/application/usecases/projects/resources/secrets/delete"
	secretslist "naokiagents/service/core/application/usecases/projects/resources/secrets/list"
	secretsupsert "naokiagents/service/core/application/usecases/projects/resources/secrets/upsert"
)

type Handler struct {
	listEnvs             *envslist.UseCase
	upsertEnv            *envsupsert.UseCase
	deleteEnv            *envsdelete.UseCase
	listSecrets          *secretslist.UseCase
	upsertSecret         *secretsupsert.UseCase
	deleteSecret         *secretsdelete.UseCase
	declaredRequirements declared.Service
}

func NewHandler(
	listEnvs *envslist.UseCase,
	upsertEnv *envsupsert.UseCase,
	deleteEnv *envsdelete.UseCase,
	listSecrets *secretslist.UseCase,
	upsertSecret *secretsupsert.UseCase,
	deleteSecret *secretsdelete.UseCase,
	declaredRequirements declared.Service,
) *Handler {
	return &Handler{
		listEnvs:             listEnvs,
		upsertEnv:            upsertEnv,
		deleteEnv:            deleteEnv,
		listSecrets:          listSecrets,
		upsertSecret:         upsertSecret,
		deleteSecret:         deleteSecret,
		declaredRequirements: declaredRequirements,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}

// statusFor maps use-case errors to HTTP status. ErrProjectNotFound
// always becomes 404; everything else falls back to defaultStatus —
// callers pass 500 for read paths and 400 for write paths where input
// validation is the more likely cause.
func statusFor(err error, defaultStatus int) int {
	if errors.Is(err, projecterrs.ErrProjectNotFound) {
		return http.StatusNotFound
	}
	return defaultStatus
}
