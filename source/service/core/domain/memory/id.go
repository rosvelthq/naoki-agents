package memory

import (
	"strings"

	domainuuid "naokiagents/service/core/domain/uuid"
)

// IsID reports whether id can name a note. Anything else is a note that does
// not exist, which spares the database a malformed uuid.
func IsID(id string) bool {
	return id == strings.TrimSpace(id) && domainuuid.IsValid(id)
}
