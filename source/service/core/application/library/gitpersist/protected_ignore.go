package gitpersist

import (
	"fmt"
	"path"
	"strings"
)

// ProtectedIgnoreWarning is returned when a tool tries to ignore .naoki/ without confirmation.
const ProtectedIgnoreWarning = `.naoki/ is the committed product contract (NAOKIFILE and companion files), not workspace junk. ` +
	`Ignoring it hides the runtime definition from git and breaks rebuilds/eval/execution. ` +
	`Do not add it to .gitignore. If you truly must (extremely rare), retry with confirm_protected=true and a non-empty reason.`

// IsProtectedIgnorePattern reports whether a .gitignore pattern would hide the
// .naoki/ contract directory (or all dot-directories, which includes it).
func IsProtectedIgnorePattern(pattern string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" || strings.HasPrefix(p, "#") {
		return false
	}
	// Negations un-ignore; never block those.
	if strings.HasPrefix(p, "!") {
		return false
	}
	normalized := normalizeIgnorePattern(p)
	switch normalized {
	case ".naoki", ".*", ".*/":
		return true
	}
	if strings.HasPrefix(normalized, ".naoki/") {
		return true
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".naoki" {
			return true
		}
	}
	return false
}

// ProtectedIgnoreLines returns non-empty gitignore lines that are protected.
func ProtectedIgnoreLines(content string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		raw := strings.TrimSpace(line)
		if raw == "" || !IsProtectedIgnorePattern(raw) {
			continue
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	return out
}

// ProtectedIgnoreLinesAdded returns protected patterns present in after but not in before.
func ProtectedIgnoreLinesAdded(before, after string) []string {
	prior := map[string]bool{}
	for _, line := range ProtectedIgnoreLines(before) {
		prior[line] = true
	}
	var added []string
	for _, line := range ProtectedIgnoreLines(after) {
		if prior[line] {
			continue
		}
		added = append(added, line)
	}
	return added
}

// StripProtectedIgnoreLines removes protected patterns from gitignore content.
// Used by emergency persist so a poisoned .gitignore cannot ship.
func StripProtectedIgnoreLines(content string) (cleaned string, removed []string) {
	if content == "" {
		return "", nil
	}
	var b strings.Builder
	first := true
	for _, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if IsProtectedIgnorePattern(trim) {
			removed = append(removed, trim)
			continue
		}
		if !first {
			b.WriteByte('\n')
		}
		first = false
		b.WriteString(line)
	}
	return b.String(), removed
}

// FormatProtectedRefuse builds a tool/feedback message for newly added protected ignores.
func FormatProtectedRefuse(added []string) string {
	return fmt.Sprintf(
		"refusing to persist .gitignore changes that ignore .naoki/: %s\n%s",
		strings.Join(added, ", "),
		ProtectedIgnoreWarning,
	)
}

// GateGitignoreWrite refuses writing a .gitignore that newly ignores .naoki/
// unless confirmProtected is set with a non-empty reason (min 12 chars).
func GateGitignoreWrite(before, after string, confirmProtected bool, reason string) (msg string, ok bool) {
	added := ProtectedIgnoreLinesAdded(before, after)
	if len(added) == 0 {
		return "", true
	}
	if !confirmProtected {
		return "WARNING: refused .gitignore write that would ignore .naoki/: " +
			strings.Join(added, ", ") + "\n" + ProtectedIgnoreWarning, false
	}
	if len(strings.TrimSpace(reason)) < 12 {
		return "confirm_protected requires reason (min 12 chars) explaining why .naoki/ must be ignored", false
	}
	return "", true
}

// WriteGuard adapts Naoki's protected .gitignore policy to the neutral runtime
// tools. Paths other than .gitignore are always allowed.
type WriteGuard struct{}

// Protects reports whether path is a .gitignore, the only file the policy guards.
func (WriteGuard) Protects(path string) bool { return IsGitignorePath(path) }

func (WriteGuard) Check(path, before, after string, confirmProtected bool, reason string) (string, bool) {
	if !IsGitignorePath(path) {
		return "", true
	}
	return GateGitignoreWrite(before, after, confirmProtected, reason)
}

// IsGitignorePath reports whether absOrRel path names a .gitignore file.
func IsGitignorePath(p string) bool {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	return path.Base(p) == ".gitignore"
}

func normalizeIgnorePattern(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(p, "**/") {
		p = strings.TrimPrefix(p, "**/")
	}
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimSuffix(p, "/**")
	return p
}
