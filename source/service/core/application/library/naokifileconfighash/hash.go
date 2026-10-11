// Package naokifileconfighash derives stable configuration identity markers.
package naokifileconfighash

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
)

// Marker identifies one applicable configuration item without carrying its value.
// Version must change whenever the configuration's effective value changes.
type Marker struct {
	Name    string
	Version string
}

// Hash returns a deterministic SHA-256 hash of name/version markers. It copies
// and sorts markers, so caller ordering does not affect the result.
func Hash(markers []Marker) string {
	sorted := append([]Marker(nil), markers...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name == sorted[j].Name {
			return sorted[i].Version < sorted[j].Version
		}
		return sorted[i].Name < sorted[j].Name
	})

	h := sha256.New()
	for _, marker := range sorted {
		_, _ = h.Write([]byte(strconv.Itoa(len(marker.Name))))
		_, _ = h.Write([]byte{':'})
		_, _ = h.Write([]byte(marker.Name))
		_, _ = h.Write([]byte(strconv.Itoa(len(marker.Version))))
		_, _ = h.Write([]byte{':'})
		_, _ = h.Write([]byte(marker.Version))
	}
	return hex.EncodeToString(h.Sum(nil))
}
