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

// NaokifileScriptCodec reads and writes standalone NSCRIPT documents — a bare
// [naokifile.Script] outside any NAOKIFILE, as consumed by `nkfile script`.
//
// Kept separate from [NaokifileParser] on purpose: only the script tooling needs
// it, and widening NaokifileParser would force every consumer and every test
// double to grow two methods they never call.
type NaokifileScriptCodec interface {
	// ParseScript turns standalone script text into a domain Script. where is a
	// caller-supplied label used to prefix positional errors.
	ParseScript(text []byte, where string) (naokifile.Script, error)

	// MarshalScript renders script as canonical NSCRIPT bytes. Deterministic
	// and idempotent under the same contract as [NaokifileParser.Marshal].
	MarshalScript(script naokifile.Script) ([]byte, error)
}
