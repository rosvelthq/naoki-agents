package lint

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/findings"
)

// Response reports every finding across every input script.
type Response struct {
	interfaces.UseCaseBaseResponse

	// OK is true when no finding has Severity error.
	OK bool

	Findings []findings.Finding
}
