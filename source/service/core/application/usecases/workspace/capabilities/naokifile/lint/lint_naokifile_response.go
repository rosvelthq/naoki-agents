package lint

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/findings"
)

// Response reports every finding across every input document.
type Response struct {
	interfaces.UseCaseBaseResponse

	// OK is true when no finding has Severity error. Warnings do not clear it
	// to false — a warning-only run is a passing run.
	OK bool

	// Findings are ordered by input index, then by the order the domain
	// produced them (validation error first, then lint warnings).
	Findings []findings.Finding

	// Fingerprints holds the content fingerprint of each document that parsed,
	// keyed by its input index. Documents that failed to parse are absent.
	Fingerprints map[int]string
}
