package helpers

import "strings"

// EffectiveWorkspaceMount returns s trimmed or [PlatformWorkspaceMount] when empty.
func EffectiveWorkspaceMount(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return PlatformWorkspaceMount
	}
	return s
}
