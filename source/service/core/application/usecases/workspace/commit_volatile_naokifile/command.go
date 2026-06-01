package commit_volatile_naokifile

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

// Response is the job note after a successful build (+ optional smoke).
type Response struct {
	interfaces.UseCaseBaseResponse

	Note string
}
