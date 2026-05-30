package library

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

// ImageRef qualifies a raw digest with registry host/repo for docker pulls.
// Falls through to digest when host or repo is empty.
func ImageRef(host, repo, digest string) string {
	if digest == "" || host == "" || repo == "" {
		return digest
	}
	return host + "/" + repo + "@" + digest
}
