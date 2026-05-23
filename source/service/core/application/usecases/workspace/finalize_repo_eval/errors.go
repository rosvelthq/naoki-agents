package finalize_repo_eval

import (
	"errors"
	"fmt"
)

// ErrAwaitingConfiguration marks missing env/secrets; terminal for the job.
var ErrAwaitingConfiguration = errors.New("awaiting_configuration")

// SmokeFailure is a tool-class smoke outcome (not infra).
type SmokeFailure struct {
	Workflow string
	LogTail  string
}

// ErrSmokeToolFailure is returned when smoke ran but the project did not pass.
// The propose loop maps this to [propose_naokifile.FeedbackSmokeFailed].
type ErrSmokeToolFailure struct {
	Workflow string
	LogTail  string
}

func (e *ErrSmokeToolFailure) Error() string {
	if e == nil {
		return "smoke failed"
	}
	return fmt.Sprintf("smoke failed in %s", e.Workflow)
}
