package naokihost

import (
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/internal/core"
)

const MaxOutputBytes = 32 * 1024

// Host exposes immutable job scope and repositories for naoki read tools.
type Host interface {
	Scope() ticketcontext.JobScope
	Repos() ticketcontext.Repos
}

// TruncateOutput caps naoki tool responses at 32 KiB.
func TruncateOutput(s string) string {
	if len(s) <= MaxOutputBytes {
		return s
	}
	return s[:MaxOutputBytes-len(core.TruncationSentinel)] + core.TruncationSentinel
}
