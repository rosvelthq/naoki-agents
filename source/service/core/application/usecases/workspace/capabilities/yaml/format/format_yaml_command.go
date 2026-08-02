package format

import (
	"naokiagents/service/core/application/interfaces"
)

// Command normalizes a batch of YAML documents without changing their meaning.
//
// Records are opaque text: this use case serves NAOKIFILE and NSCRIPT alike and
// is not told which is which. Filenames are a presentation fact, and stdin and
// --text have none, so the kind is sniffed per record rather than declared.
type Command struct {
	interfaces.UseCaseBaseCommand

	Records []string
}
