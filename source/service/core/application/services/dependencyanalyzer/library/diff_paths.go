package library

import (
	"regexp"
	"strings"
)

var diffPathRE = regexp.MustCompile(`^\+\+\+ b/(.+)$`)

// PathsFromUnifiedDiff extracts changed file paths from a unified diff.
func PathsFromUnifiedDiff(diff string) []string {
	if strings.TrimSpace(diff) == "" {
		return nil
	}
	seen := map[string]struct{}{}
	var out []string
	for _, line := range strings.Split(diff, "\n") {
		m := diffPathRE.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) != 2 {
			continue
		}
		p := normalizePath(m[1])
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}
