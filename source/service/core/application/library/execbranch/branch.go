// Package execbranch holds shared naming for Naoki execution feature branches.
// Lives under application/library so services may use it without importing usecases.
package execbranch

import (
	"fmt"
	"strings"
)

// Name is the deterministic execution feature branch for one ticket.
func Name(ticketID string) string {
	return fmt.Sprintf("naoki/exec/%s/1", ticketID)
}

// SplitFullName parses "owner/repo" into owner and repo segments.
func SplitFullName(full string) (owner, name string, err error) {
	parts := strings.SplitN(full, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
	}
	return parts[0], parts[1], nil
}
