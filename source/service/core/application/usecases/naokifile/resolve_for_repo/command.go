package resolve_for_repo

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

// Command names a single repository whose NAOKIFILE the caller wants to
// load. Resolution applies the precedence rule (repo blob over database
// draft); the caller does not pick a source.
type Command struct {
	interfaces.UseCaseBaseCommand

	// RepoID is the [vcs.Repository.ID] of the target repository — the
	// identity row added in step 06, not the join row.
	RepoID string
}

// Response carries the raw, un-parsed NAOKIFILE bytes plus the [Origin]
// that produced them. Parsing happens in the next stage (the
// orchestrator's responsibility) so this usecase has a single concern:
// "where did the bytes come from".
type Response struct {
	interfaces.UseCaseBaseResult

	// Content is the raw, user-authored NAOKIFILE source bytes.
	Content []byte

	// Origin tags whether the content came from the repo blob or the
	// database draft.
	Origin naokifile.Origin

	// SupersededOrigin is non-nil when a database draft exists but was
	// bypassed because the repo blob won precedence. The orchestrator
	// uses this signal to fire a "cleanup draft" hint to the UI; it does
	// not cause cleanup automatically.
	SupersededOrigin *naokifile.Origin
}
