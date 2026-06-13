package commit

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command persists canonical NAOKIFILE bytes, evaluates, and finalizes the build.
type Command struct {
	interfaces.UseCaseBaseCommand

	RepoID        string
	CanonicalYAML []byte
	Log           output.Logger
}
