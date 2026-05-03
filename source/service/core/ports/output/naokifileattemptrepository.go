package output

import (
	"context"

	"naokiagents/service/core/domain/naokifileattempt"
)

// NaokifileAttemptRepository persists the per-attempt log of the
// agentic NAOKIFILE evaluation loop. The handler inserts one row per
// propose iteration so the dashboard can answer "how many attempts
// did this repo take, and what kept failing?" without parsing logs.
type NaokifileAttemptRepository interface {
	// Insert appends one attempt row. The repository assigns ID and
	// CreatedAt if zero.
	Insert(ctx context.Context, a naokifileattempt.Attempt) error
}
