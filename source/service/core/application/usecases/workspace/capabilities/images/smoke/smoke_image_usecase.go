package smoke

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the project-level smoke phase. Its single
// concerns: resolve the smoke entry from the NAOKIFILE, build the
// SmokeInput, call the smoker, persist the verdict.
type UseCase struct {
	smoker output.ImageSmoker
	builds output.RepoImageBuildRepository
	now    func() time.Time
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the usecase. now defaults to time.Now when nil —
// tests inject a deterministic clock.
func NewUseCase(smoker output.ImageSmoker, builds output.RepoImageBuildRepository, now func() time.Time) *UseCase {
	if now == nil {
		now = time.Now
	}
	return &UseCase{smoker: smoker, builds: builds, now: now}
}
