package lint

import (
	"naokiagents/service/core/application/interfaces"
)

// Command lints a batch of NAOKIFILE documents supplied as text.
type Command struct {
	interfaces.UseCaseBaseCommand

	// Naokifiles are the raw document contents, in caller order. Findings refer
	// back to this slice by index.
	Naokifiles []string
}
