package jobenqueue

import "strings"

// JobConfiguration holds optional enqueue overrides set by callers.
type JobConfiguration struct {
	CustomMaxAttempts    int
	CustomIdempotencyKey string
}

func (c JobConfiguration) IdempotencyKeyOrDefaults(defaultKey string) string {
	if k := strings.TrimSpace(c.CustomIdempotencyKey); k != "" {
		return k
	}
	return defaultKey
}

func (c JobConfiguration) MaxAttemptsOrDefaults(defaultAttempts int) int {
	if c.CustomMaxAttempts > 0 {
		return c.CustomMaxAttempts
	}
	return defaultAttempts
}
