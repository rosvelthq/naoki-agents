package naokifileagent

import "naokiagents/service/core/application/interfaces"

// Response reports whether the loop finished with a buildable image.
type Response struct {
	interfaces.UseCaseBaseResult

	// Note is set when Succeeded is true (digest summary).
	Note string
	// Succeeded means build (+ smoke when wired) passed.
	Succeeded bool
}
