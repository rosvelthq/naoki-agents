package naokihost

import (
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/internal/core"
)

const MaxOutputBytes = 32 * 1024

// Host exposes immutable tenant scope and repositories for naoki tools.
type Host interface {
	OrganizationID() string
	ProjectID() (string, bool)
	PrimaryTicketID() (string, bool)
	Repos() ticketcontext.Repos
}

// TruncateOutput caps naoki tool responses at 32 KiB.
func TruncateOutput(s string) string {
	if len(s) <= MaxOutputBytes {
		return s
	}
	return s[:MaxOutputBytes-len(core.TruncationSentinel)] + core.TruncationSentinel
}
