package output

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileParser turns NAOKIFILE source text into a normalized domain value.
// The wire format (YAML, JSON, …) is an adapter concern; the domain only
// consumes the resulting [naokifile.Naokifile].
//
// Contract — true for any implementation:
//   - the returned Naokifile is in canonical form (UPPERCASE keys
//     internally, step order preserved, no comments).
//   - the returned NormalizedBytes are deterministic and idempotent:
//     re-parsing them yields a byte-identical NormalizedBytes.
//   - unknown top-level keys are an error, not a silent drop.
type NaokifileParser interface {
	Parse(ctx context.Context, text []byte) (naokifile.ParseResult, error)

	// Marshal renders n as canonical NAOKIFILE bytes with uniform
	// double-quoted string style. Used by the proposer to standardize
	// LLM-generated drafts before persistence — independent of the
	// parser's NormalizedBytes form (which is intended for blob
	// ingestion, not draft canonicalization).
	Marshal(n naokifile.Naokifile) ([]byte, error)
}
