package gitpersist

import (
	"path"
	"strings"
)

// secretPathGlobs refuse persist when matched (no commit/push).
var secretPathGlobs = []string{
	".env",
	".env.*",
	"*.pem",
	"*.key",
	"*.p12",
	"*.pfx",
	"*.keystore",
	"id_rsa",
	"id_rsa.*",
	"id_ed25519",
	"id_ed25519.*",
	"credentials.json",
	"secrets.yaml",
	"secrets.yml",
	"*.secret",
}

// FindSecretPaths returns dirty paths that match secret-like globs (case-insensitive).
func FindSecretPaths(paths []string) []string {
	var hits []string
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		base := path.Base(p)
		for _, g := range secretPathGlobs {
			if matchGlobFold(base, g) || matchGlobFold(p, g) {
				hits = append(hits, p)
				seen[p] = true
				break
			}
		}
	}
	return hits
}

func matchGlobFold(name, pattern string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return err == nil && ok
}

// PorcelainPaths extracts pathnames from `git status --porcelain` output.
// Rename/copy lines (R/C in the XY status) use "old -> new"; other lines keep
// the full path even when the filename itself contains " -> ".
func PorcelainPaths(stdout string) []string {
	var paths []string
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		xy := line[:2]
		entry := strings.TrimSpace(line[3:])
		if entry == "" {
			continue
		}
		if isRenameOrCopyStatus(xy) && strings.Contains(entry, " -> ") {
			parts := strings.SplitN(entry, " -> ", 2)
			entry = strings.TrimSpace(parts[len(parts)-1])
		}
		entry = strings.Trim(entry, `"`)
		if entry != "" {
			paths = append(paths, entry)
		}
	}
	return paths
}

func isRenameOrCopyStatus(xy string) bool {
	if len(xy) < 1 {
		return false
	}
	for _, c := range xy {
		if c == 'R' || c == 'C' {
			return true
		}
	}
	return false
}
