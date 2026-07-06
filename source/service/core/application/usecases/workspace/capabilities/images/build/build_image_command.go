package build

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Command hands in a parsed Naokifile. Which input source produced it
// (file, API body, git blob) is not the usecase's concern.
type Command struct {
	interfaces.UseCaseBaseCommand
	Naokifile naokifile.Naokifile

	// Log is optional; nil uses the logger from [NewUseCase].
	Log output.Logger
}
