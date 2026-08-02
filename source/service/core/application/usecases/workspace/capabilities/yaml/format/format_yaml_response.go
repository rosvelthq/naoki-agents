package format

import (
	"naokiagents/service/core/application/interfaces"
)

// Response returns the normalized form of every input record.
type Response struct {
	interfaces.UseCaseBaseResponse

	// Formatted is positionally aligned with Command.Records.
	Formatted []string
}
