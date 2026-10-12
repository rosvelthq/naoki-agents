package usecasehttperr

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

// WriteModelPolicyError answers 403 when the organization disabled the model a
// turn asked for (or every model). Turn handlers call it before their own map.
func WriteModelPolicyError(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, llmmodelpolicy.ErrModelNotEnabled) {
		return false
	}
	httputil.WriteError(w, http.StatusForbidden, err.Error())
	return true
}
