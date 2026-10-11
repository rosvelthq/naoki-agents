// Package naokifilepipeline coordinates pinned NAOKIFILE operations.
package naokifilepipeline

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var ErrInvalidOperation = errors.New("naokifilepipeline: invalid operation request")

type service struct {
	parser      output.NaokifileParser
	builder     output.ImageBuilder
	evaluations output.NaokifileEvaluationRepository
	queue       output.JobQueue // optional: the current port cannot request durable cancellation.
}

var _ interfaces.NaokifilePipelineService = (*service)(nil)

func NewService(
	parser output.NaokifileParser,
	builder output.ImageBuilder,
	evaluations output.NaokifileEvaluationRepository,
	queue output.JobQueue,
) interfaces.NaokifilePipelineService {
	if parser == nil {
		panic("naokifilepipeline: parser is required")
	}
	if builder == nil {
		panic("naokifilepipeline: image builder is required")
	}
	if evaluations == nil {
		panic("naokifilepipeline: evaluation repository is required")
	}
	return &service{parser: parser, builder: builder, evaluations: evaluations, queue: queue}
}

func validateOperation(request interfaces.NaokifileOperationRequest) error {
	if request.Scope.OrganizationID == "" || request.Scope.ProjectID == "" || request.Scope.RepositoryID == "" ||
		request.RevisionID == "" || !request.Source.Kind.IsValid() {
		return ErrInvalidOperation
	}
	return nil
}
