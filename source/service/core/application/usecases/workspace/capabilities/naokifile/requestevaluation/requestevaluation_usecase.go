package requestevaluation

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// UseCase creates a durable evaluation and enqueues NAOKIFILE_EVALUATION.
type UseCase struct {
	revisions   output.NaokifileRevisionRepository
	evaluations output.NaokifileEvaluationRepository
	dispatch    interfaces.JobDispatchService
}

func NewUseCase(
	revisions output.NaokifileRevisionRepository,
	evaluations output.NaokifileEvaluationRepository,
	dispatch interfaces.JobDispatchService,
) *UseCase {
	if revisions == nil {
		panic("requestevaluation: revisions is required")
	}
	if evaluations == nil {
		panic("requestevaluation: evaluations is required")
	}
	if dispatch == nil {
		panic("requestevaluation: dispatch is required")
	}
	return &UseCase{revisions: revisions, evaluations: evaluations, dispatch: dispatch}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID       string
	ProjectID            string
	RepositoryID         string
	RevisionID           string
	Operation            naokifile.Operation
	IdempotencyKey       string
	RequestedByAccountID string
	ConfigHash           string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Evaluation *naokifile.Evaluation
	JobID      string
	Enqueued   bool
}
