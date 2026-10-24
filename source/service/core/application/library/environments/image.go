package environments

import "strings"

// ImageDigest extracts the bare digest stored in workspace build rows.
func ImageDigest(ref string) string {
	if _, digest, ok := strings.Cut(ref, "@"); ok {
		return digest
	}
	return ref
}
