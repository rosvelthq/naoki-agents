package job

// Kind identifies the phase / activity a job represents. The full catalog
// matches flows.en.md — workers for EXECUTION / DECOMPOSITION / CODE_REVIEW
// may still be stubs in the current commit, but the kinds are recognised
// here (and in the jobs.kind CHECK constraint) so the post-evaluation
// branching can enqueue them without staging migrations alongside code.
type Kind string

const (
	KindEvaluation          Kind = "TICKETS_EVALUATION"
	KindExecution           Kind = "TICKETS_EXECUTION"
	KindDecomposition       Kind = "DECOMPOSITION"
	KindCodeReview          Kind = "CODE_REVIEW"
	KindNaokifileEvaluation Kind = "NAOKIFILE_EVALUATION"
)

var validKinds = map[Kind]bool{
	KindEvaluation:          true,
	KindExecution:           true,
	KindDecomposition:       true,
	KindCodeReview:          true,
	KindNaokifileEvaluation: true,
}

// IsValid reports whether k is a recognised kind.
func (k Kind) IsValid() bool {
	return validKinds[k]
}

func (k Kind) String() string { return string(k) }
