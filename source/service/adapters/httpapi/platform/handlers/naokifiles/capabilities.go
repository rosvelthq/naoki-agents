package naokifiles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// labCapabilities is what this caller may do in this project, answered by the
// same enforcer the routes use.
//
// These were hardcoded true, so the Lab showed every action as available to
// everyone and a forbidden user only found out from a 403 after clicking.
type labCapabilities struct {
	Write    bool
	Evaluate bool
	Chat     bool
	Promote  bool
}

// resolveCapabilities fails closed: any enforcer or context problem answers "no".
func resolveCapabilities(r *http.Request, projectID string) labCapabilities {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok || projectID == "" {
		return labCapabilities{}
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return labCapabilities{}
	}
	enforcer := di.MustGet[output.PermissionEnforcer](scope)
	can := func(action string) bool {
		return enforcer.CanInProject(r.Context(), acct.ID, projectID, "naokifile", action) == nil
	}
	return labCapabilities{
		Write:    can("write"),
		Evaluate: can("evaluate"),
		Chat:     can("chat"),
		Promote:  can("promote"),
	}
}
