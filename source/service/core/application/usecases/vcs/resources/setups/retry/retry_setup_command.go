package retry

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
)

var (
	ErrSetupNotFound = errors.New("repository setup not found in this project")
	// ErrNotRetryable: the setup is still running, or its repository is
	// already linked (a linked repository is retried from its own settings).
	ErrNotRetryable = errors.New("repository setup cannot be retried")
)

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
	SetupID   string
}
