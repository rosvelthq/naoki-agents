package workers

import (
	"errors"
)

// ErrBlocked is deprecated — handlers should implement IsHandleable instead.
// Kept temporarily for handlers that have not yet migrated.
var ErrBlocked = errors.New("job blocked on unmet dependency")
