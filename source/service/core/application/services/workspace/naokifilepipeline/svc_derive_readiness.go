package naokifilepipeline

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) DeriveReadiness(_ context.Context, request interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	if err := validateOperation(request); err != nil {
		return interfaces.NaokifileOperationOutcome{Code: interfaces.NaokifileOperationInvalidInput}, err
	}
	overall := naokifile.DeriveOverall(request.ReadinessInput)
	readiness := naokifile.Readiness{
		Overall:        overall,
		RequiredAction: naokifile.DeriveRequiredAction(overall, request.ReadinessInput),
	}
	if request.ReadinessInput.HeadValid {
		readiness.Document = naokifile.DocumentValid
	} else if request.ReadinessInput.HasAnyDocument {
		readiness.Document = naokifile.DocumentStale
	} else {
		readiness.Document = naokifile.DocumentMissing
	}
	if request.ReadinessInput.ImageSucceeded {
		readiness.Image = naokifile.ImageReady
	} else if request.ReadinessInput.ActiveEvaluation {
		readiness.Image = naokifile.ImageBuilding
	} else {
		readiness.Image = naokifile.ImageMissing
	}
	if request.ReadinessInput.HasCheckScript {
		if request.ReadinessInput.SmokePassed {
			readiness.Smoke = naokifile.SmokePassed
		} else if request.ReadinessInput.ActiveEvaluation {
			readiness.Smoke = naokifile.SmokeRunning
		} else {
			readiness.Smoke = naokifile.SmokeFailed
		}
	} else {
		readiness.Smoke = naokifile.SmokeNotConfigured
	}
	return interfaces.NaokifileOperationOutcome{
		Code:      interfaces.NaokifileOperationSucceeded,
		Readiness: readiness,
	}, nil
}
