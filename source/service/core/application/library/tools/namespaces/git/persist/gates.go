package persist

import (
	"strings"

	"naokiagents/service/core/application/library/gitpersist"
)

// junkDirNames are appended to .gitignore when seen as untracked (deterministic).
var junkDirNames = []string{
	"node_modules",
	"vendor",
	"dist",
	".next",
	"target",
	"__pycache__",
	".venv",
	"venv",
	"coverage",
	".turbo",
	".cache",
}

func findSecretPaths(paths []string) []string {
	return gitpersist.FindSecretPaths(paths)
}

func findJunkDirs(paths []string) []string {
	var hits []string
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(strings.TrimSuffix(p, "/"))
		if p == "" {
			continue
		}
		for _, seg := range strings.Split(p, "/") {
			for _, junk := range junkDirNames {
				if seg == junk && !seen[junk] {
					hits = append(hits, junk+"/")
					seen[junk] = true
				}
			}
		}
	}
	return hits
}

func porcelainPaths(stdout string) []string {
	return gitpersist.PorcelainPaths(stdout)
}

// pathHasJunkSeg reports whether any path segment is a known junk directory name.
func pathHasJunkSeg(p string) bool {
	p = strings.TrimSpace(strings.TrimSuffix(p, "/"))
	for _, seg := range strings.Split(p, "/") {
		for _, junk := range junkDirNames {
			if seg == junk {
				return true
			}
		}
	}
	return false
}
