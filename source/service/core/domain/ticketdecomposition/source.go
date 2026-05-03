// Package ticketdecomposition is the domain type for the per-attempt log
// of the DECOMPOSITION worker. One Attempt is recorded per decomposition
// run for a parent ticket and lists the child tickets it produced.
//
// Spec: .context/plan/IP-184/22-flow-workers/01-decomposition-domain.md
package ticketdecomposition

// Source distinguishes how a decomposition row got into
// `ticket_decompositions`. Mirrors ticket.EvaluationSource — the
// "manual" path is reserved for a future override; v1 only emits
// "AUTOMATED".
type Source string

const (
	SourceAutomated Source = "AUTOMATED"
	SourceManual    Source = "MANUAL"
)

// IsValid reports whether s is a recognised source.
func (s Source) IsValid() bool {
	switch s {
	case SourceAutomated, SourceManual:
		return true
	}
	return false
}
