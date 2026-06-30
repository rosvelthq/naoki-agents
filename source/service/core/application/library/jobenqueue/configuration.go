package jobenqueue

import "strings"

// JobConfiguration holds optional enqueue overrides set by callers.
type JobConfiguration struct {
	OrgID                string
	CustomMaxAttempts    int
	CustomIdempotencyKey string
	CustomPriority       int
}

// OrganizationID returns the explicit organization ID, if any.
func (c JobConfiguration) OrganizationID() string {
	return strings.TrimSpace(c.OrgID)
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

func (c JobConfiguration) PriorityOrDefaults(defaultPriority int) int {
	if c.CustomPriority > 0 {
		return c.CustomPriority
	}
	return defaultPriority
}

// OrgScopedKey prefixes key with org:{id}: when orgID is set, so global
// idempotency and lock keys do not collide across organizations (D-01).
func OrgScopedKey(orgID, key string) string {
	orgID = strings.TrimSpace(orgID)
	key = strings.TrimSpace(key)
	if orgID == "" || key == "" {
		return key
	}
	prefix := "org:" + orgID + ":"
	if strings.HasPrefix(key, prefix) {
		return key
	}
	return prefix + key
}
