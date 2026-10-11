package internal

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/ports/output"
)

// Deps wires NAOKIFILE tools for any agent that has a workspace.
//
// Scope resolves a workspace short name to its project/repository, and it is a
// function rather than a map because interactive sessions provision their
// workspace mid-turn: a map captured when the tools were built would be empty
// exactly when the agent first needs it. Returning false yields a typed blocked
// result.
//
// Ledger is where these tools deposit what they proved, so the completion gate
// can decide whether done may run. Nil where there is no gate.
type Deps struct {
	Parser   output.NaokifileParser
	Pipeline interfaces.NaokifilePipelineService
	Scope    func(ctx context.Context, workspace string) (interfaces.NaokifileScope, bool)
	Ledger   *completiongate.Ledger
}

// Configured reports whether validate/test tools should be injected.
func (d Deps) Configured() bool {
	return d.Parser != nil && d.Scope != nil
}
