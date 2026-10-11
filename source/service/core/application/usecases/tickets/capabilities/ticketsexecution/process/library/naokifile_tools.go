package library

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/naokifile/completiongate"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	"naokiagents/service/core/ports/output"
)

// NaokifileToolDeps builds workspace-scoped NAOKIFILE tool wiring for one
// execution run. The ledger is shared with the completion gate: these tools
// write what they proved, the gate reads it.
func NaokifileToolDeps(resolved *Resolved, sessions []*Session, parser output.NaokifileParser, pipeline interfaces.NaokifilePipelineService, ledger *completiongate.Ledger) nfworkspace.Deps {
	scopes := make(map[string]interfaces.NaokifileScope, len(sessions))
	for _, s := range sessions {
		if s == nil {
			continue
		}
		scopes[s.Env.ShortName] = interfaces.NaokifileScope{
			OrganizationID: resolved.OrganizationID,
			ProjectID:      resolved.ProjectID,
			RepositoryID:   s.Env.Repo.ID,
		}
	}
	return nfworkspace.Deps{
		Parser:   parser,
		Pipeline: pipeline,
		Ledger:   ledger,
		// Execution bootstraps every workspace up front, so the mapping is
		// already settled by the time the agent can call anything.
		Scope: func(_ context.Context, workspace string) (interfaces.NaokifileScope, bool) {
			scope, ok := scopes[workspace]
			return scope, ok
		},
	}
}
