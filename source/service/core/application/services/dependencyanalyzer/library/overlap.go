package library

import (
	"path/filepath"
	"strings"
)

const fileOverlapRatioThreshold = 0.30

// FileOverlapResult is the outcome of comparing candidate paths with peer paths.
type FileOverlapResult struct {
	Confidence      float64
	OverlapPaths    []string
	OverlapRatio    float64
	SkippedNoInputs bool
}

// DetectFileOverlap scores path intersection between a dependent ticket and a peer.
// When candidatePaths is empty the rule is skipped (SkippedNoInputs=true).
//
// Deprecated: depends on CandidatePaths quality; no repo tree walk. IP-438.
func DetectFileOverlap(candidatePaths, peerPaths []string) FileOverlapResult {
	if len(candidatePaths) == 0 {
		return FileOverlapResult{SkippedNoInputs: true}
	}
	candidates := normalizePathSet(candidatePaths)
	peerSet := normalizePathSet(peerPaths)
	if len(candidates) == 0 || len(peerSet) == 0 {
		return FileOverlapResult{OverlapRatio: 0}
	}

	var overlap []string
	for p := range candidates {
		if pathOverlaps(p, peerSet) {
			overlap = append(overlap, p)
		}
	}
	ratio := float64(len(overlap)) / float64(len(candidates))
	conf := overlapConfidence(ratio)
	return FileOverlapResult{
		Confidence:   conf,
		OverlapPaths: overlap,
		OverlapRatio: ratio,
	}
}

func overlapConfidence(ratio float64) float64 {
	if ratio <= fileOverlapRatioThreshold {
		return ratio
	}
	conf := 0.71 + (ratio-fileOverlapRatioThreshold)*2.0
	if conf > 1.0 {
		return 1.0
	}
	return conf
}

func normalizePathSet(paths []string) map[string]struct{} {
	out := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		p = normalizePath(p)
		if p == "" {
			continue
		}
		out[p] = struct{}{}
	}
	return out
}

func pathOverlaps(candidate string, peerSet map[string]struct{}) bool {
	if _, ok := peerSet[candidate]; ok {
		return true
	}
	clean := filepath.Clean(candidate)
	for peer := range peerSet {
		if strings.HasPrefix(peer, clean+"/") || strings.HasPrefix(clean, peer+"/") {
			return true
		}
		if strings.HasPrefix(peer, "supabase/migrations/") && strings.HasPrefix(clean, "supabase/migrations/") {
			return true
		}
	}
	return false
}
