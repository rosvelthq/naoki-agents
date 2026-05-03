package naokifile

// Origin tags where a NAOKIFILE's source bytes came from. It is carried
// alongside [ParseResult] through the evaluation flow so adapters can log
// which source was used and the orchestrator can decide whether to propose
// a commit or surface a "supersede" prompt.
//
// Spec: .context/plan/IP-184/07-virtual-naokifile-and-per-repo-eval.md
type Origin string

const (
	// OriginRepoBlob is a NAOKIFILE checked into the repository tree at
	// the default branch. Once present, it is the source of truth and
	// takes precedence over any database draft.
	OriginRepoBlob Origin = "repo_blob"

	// OriginDatabase is a "virtual" NAOKIFILE persisted in our database —
	// a draft for a repo that has not yet adopted one, or a working
	// override during spec iteration.
	OriginDatabase Origin = "database"
)
