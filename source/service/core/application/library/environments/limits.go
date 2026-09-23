package environments

import (
	"naokiagents/service/core/application/library/environments/limits"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

// LimitsFromNaokifile forwards to limits.FromNaokifile, which lives in a leaf
// package so the ticket execution library can use it too without an import cycle.
func LimitsFromNaokifile(env naokifile.Environment) ecosystem.Limits {
	return limits.FromNaokifile(env)
}
