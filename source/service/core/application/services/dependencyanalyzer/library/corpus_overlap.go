package library

import (
	"path/filepath"
	"strings"
)

// SupplementCandidatesFromCorpus adds peer paths mentioned in ticket text when
// explicit candidate extraction returned nothing.
func SupplementCandidatesFromCorpus(corpus string, peerPaths []string) []string {
	if strings.TrimSpace(corpus) == "" || len(peerPaths) == 0 {
		return nil
	}
	lower := strings.ToLower(corpus)
	seen := map[string]struct{}{}
	var out []string
	for _, raw := range peerPaths {
		p := normalizePath(raw)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		if corpusMentionsPath(lower, p) {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

func corpusMentionsPath(lowerCorpus, path string) bool {
	if strings.Contains(lowerCorpus, strings.ToLower(path)) {
		return true
	}
	base := filepath.Base(path)
	if base != "" && base != "." && strings.Contains(lowerCorpus, strings.ToLower(base)) {
		return true
	}
	dir := filepath.Dir(path)
	if dir != "." && dir != "" && strings.Contains(lowerCorpus, strings.ToLower(dir)) {
		return true
	}
	return false
}
