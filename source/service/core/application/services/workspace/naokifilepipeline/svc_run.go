package naokifilepipeline

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) Run(ctx context.Context, request interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	if err := validateOperation(request); err != nil || len(request.Content) == 0 {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationRun, Code: interfaces.NaokifileOperationInvalidInput}, ErrInvalidOperation
	}
	parsed, err := s.parser.Parse(ctx, request.Content)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationRun, Code: interfaces.NaokifileOperationInvalidInput}, err
	}
	if _, ok := parsed.Naokifile.Workflows.Scripts[naokifile.RunScriptName]; !ok {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationRun, Code: interfaces.NaokifileOperationNotConfigured}, nil
	}
	return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationRun, Code: interfaces.NaokifileOperationNotImplemented}, nil
}
