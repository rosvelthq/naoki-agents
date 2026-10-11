package commit

import "naokiagents/service/core/application/library/naokifilepipeline"

// Typed commit-path failures for agent feedback classification.
var (
	ErrParse   = naokifilepipeline.ErrParse
	ErrMarshal = naokifilepipeline.ErrMarshal
)
