package tool

import (
	"fmt"
	"strings"
)

// TruncateOutput applies symmetric head+tail truncation to s.
// If len(s) <= maxLen it is returned unchanged.
func TruncateOutput(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	half := maxLen / 2
	marker := fmt.Sprintf("\n\n[truncated %d chars]\n\n", len(s)-maxLen)
	return s[:half] + marker + s[len(s)-half:]
}

// TruncateLines keeps at most maxLines lines using the same
// symmetric head+tail approach.
func TruncateLines(s string, maxLines int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= maxLines {
		return s
	}
	half := maxLines / 2
	head := lines[:half]
	tail := lines[len(lines)-half:]
	marker := fmt.Sprintf("[truncated %d lines]", len(lines)-maxLines)
	return strings.Join(head, "\n") + "\n" + marker + "\n" + strings.Join(tail, "\n")
}

// TruncateError caps an error string at MaxErrorLen.
func TruncateError(s string) string {
	return TruncateOutput(s, MaxErrorLen)
}

// ClampLineWidth truncates each line in s to maxWidth characters.
func ClampLineWidth(s string, maxWidth int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if len(line) > maxWidth {
			lines[i] = line[:maxWidth] + "..."
		}
	}
	return strings.Join(lines, "\n")
}
