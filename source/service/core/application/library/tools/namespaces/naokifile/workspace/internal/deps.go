package internal

import (
	"context"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// BuildOutcome is what a successful image build reported back. The fingerprint
// is the part that matters to an agent: it identifies the image a rebuilt
// environment would resolve to.
type BuildOutcome struct {
	Fingerprint string
	ImageRef    string
	Cached      bool
}

// BuildFunc builds the image a parsed document declares, the same way the
// platform builds it for real.
//
// It is a function rather than a port so these tools stay out of the wiring:
// the caller that already owns the build usecase adapts it in a couple of
// lines. A deployment with no builder leaves it nil, and the tool answers
// OPERATION_UNAVAILABLE rather than implying the build passed.
type BuildFunc func(ctx context.Context, nf naokifile.Naokifile) (BuildOutcome, error)

// Deps wires NAOKIFILE tools for any agent that has a workspace.
//
// Ledger is where these tools deposit what they proved, so the completion gate
// can decide whether done may run. Nil where there is no gate.
type Deps struct {
	Parser output.NaokifileParser
	Build  BuildFunc
	Ledger *completiongate.Ledger
}

// Configured reports whether validate/test tools should be injected. Without a
// parser neither tool can say anything.
func (d Deps) Configured() bool { return d.Parser != nil }
