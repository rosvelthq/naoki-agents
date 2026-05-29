package reponame

import (
	"fmt"
	"strings"
)

// SplitFullName parses "owner/repo" into owner and repo segments.
func SplitFullName(full string) (owner, name string, err error) {
	parts := strings.SplitN(full, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
	}
	return parts[0], parts[1], nil
}
