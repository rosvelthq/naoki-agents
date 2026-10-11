package naokifilepipeline

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) BuildServe(ctx context.Context, request interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	if err := validateOperation(request); err != nil || len(request.Content) == 0 {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuildServe, Code: interfaces.NaokifileOperationInvalidInput}, ErrInvalidOperation
	}
	parsed, err := s.parser.Parse(ctx, request.Content)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuildServe, Code: interfaces.NaokifileOperationInvalidInput}, err
	}
	scripts := parsed.Naokifile.Workflows.Scripts
	if _, ok := scripts[naokifile.BuildScriptName]; !ok {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuildServe, Code: interfaces.NaokifileOperationNotConfigured}, nil
	}
	if _, ok := scripts[naokifile.StartScriptName]; !ok {
		return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuildServe, Code: interfaces.NaokifileOperationNotConfigured}, nil
	}
	return interfaces.NaokifileOperationOutcome{Operation: naokifile.OperationBuildServe, Code: interfaces.NaokifileOperationNotImplemented}, nil
}
