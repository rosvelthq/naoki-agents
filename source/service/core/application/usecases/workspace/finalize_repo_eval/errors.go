package finalize_repo_eval

import "errors"

// ErrAwaitingConfiguration marks missing env/secrets; terminal for the job.
var ErrAwaitingConfiguration = errors.New("awaiting_configuration")

// SmokeFailure is a tool-class smoke outcome (not infra).
type SmokeFailure struct {
	Workflow string
	LogTail  string
}
