package job

// Kind identifies the phase / activity a job represents. The full catalog
// matches flows.en.md. The set is open — no CHECK constraint on the table;
// valid values live here in the Go domain.
type Kind string

const (
	KindEvaluation               Kind = "TICKETS_EVALUATION"
	KindExecution                Kind = "TICKETS_EXECUTION"
	KindDecomposition            Kind = "DECOMPOSITION"
	KindCodeReview               Kind = "CODE_REVIEW"
	KindNaokifileEvaluation      Kind = "NAOKIFILE_EVALUATION"
	KindRepositoryInitialization Kind = "REPOSITORY_INITIALIZATION"
	KindSendEmail                Kind = "SEND_EMAIL"
	KindOutboundCheck            Kind = "OUTBOUND_CHECK"
)

func (k Kind) String() string { return string(k) }

// IsValid reports whether k is one of the known job kinds.
func (k Kind) IsValid() bool {
	switch k {
	case KindEvaluation, KindExecution, KindDecomposition, KindCodeReview, KindNaokifileEvaluation, KindRepositoryInitialization, KindSendEmail, KindOutboundCheck:
		return true
	}
	return false
}
