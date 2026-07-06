package set

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

// Command sets (creates or replaces) the acting account's avatar. AccountID is
// the owner from the bearer token — account avatars are owner-only, auth tier,
// no organization header (D-19).
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID   string
	ContentType string
	Size        int64
	Content     io.Reader
}
