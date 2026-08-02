package library

import (
	"naokiagents/service/core/application/library/naokifile/completiongate"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	"naokiagents/service/core/ports/output"
)

// NaokifileToolDeps wires the NAOKIFILE tools for one execution run. The ledger
// is shared with the completion gate: these tools write what they proved, the
// gate reads it.
func NaokifileToolDeps(parser output.NaokifileParser, build nfworkspace.BuildFunc, ledger *completiongate.Ledger) nfworkspace.Deps {
	return nfworkspace.Deps{
		Parser: parser,
		Build:  build,
		Ledger: ledger,
	}
}
