// Package persist_virtual_draft is the single write path from an
// in-memory / agent "volatile" canonical NAOKIFILE into
// virtual_naokifiles ([output.NaokifileRepository.Upsert]).
//
// Callers validate and canonicalize YAML before invoking; this package
// persists only. Keeps the NAOKIFILE_EVAL pipeline honest: no silent
// equivalence between "draft in RAM" and "draft in DB".
package persist_virtual_draft
