package gitcloneurl

import (
	"fmt"
	"net/url"
	"strings"
)

// OwnerRepoFromRemoteURL extracts owner and repo from a GitHub HTTPS remote URL,
// including ones with embedded installation tokens (x-access-token:…@github.com/…).
func OwnerRepoFromRemoteURL(raw string) (owner, repo string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", fmt.Errorf("gitcloneurl: empty remote URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("gitcloneurl: parse remote URL: %w", err)
	}
	path := strings.Trim(u.Path, "/")
	path = strings.TrimSuffix(path, ".git")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("gitcloneurl: remote URL missing owner/repo: %q", raw)
	}
	return parts[0], parts[1], nil
}
