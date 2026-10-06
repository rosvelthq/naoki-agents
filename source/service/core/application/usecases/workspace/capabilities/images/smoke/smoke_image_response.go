package smoke

import (
	"errors"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/repoimagebuild"
)

type Response struct {
	interfaces.UseCaseBaseResponse

	Status        repoimagebuild.SmokeStatus
	FailedIn      string
	ExitCode      int
	FailedStep    int
	FailedCommand string
	Message       string
	LogTail       string
	Duration      time.Duration
}

// ErrSmokeFailed is the typed error returned when smoke ran end-to-end
// but the project did not pass. The propose loop (step 18) routes it
// as SMOKE_FAILED feedback. The usecase wraps the underlying smoker
// result so the caller can still inspect it via [errors.As].
var ErrSmokeFailed = errors.New("smoke failed")
