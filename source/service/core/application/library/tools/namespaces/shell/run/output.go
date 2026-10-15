package run

import (
	"strconv"
	"strings"
)

// ParseOutput recognizes shell_run's compact text output. matched is false for
// other tool output formats, including the legacy JSON shape.
func ParseOutput(content string) (ok bool, exit int, timedOut bool, matched bool) {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "exit: ") {
		return false, 0, false, false
	}
	header := strings.TrimPrefix(lines[0], "exit: ")
	switch {
	case strings.HasPrefix(header, "timeout after "):
		exit, timedOut, matched = -1, true, true
	case strings.HasPrefix(header, "killed by a signal "):
		exit, matched = -1, true
	default:
		value, _, found := strings.Cut(header, " · ")
		if !found {
			return false, 0, false, false
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return false, 0, false, false
		}
		exit, matched = parsed, true
	}
	switch lines[1] {
	case "ok: true":
		return true, exit, timedOut, matched
	case "ok: false":
		return false, exit, timedOut, matched
	}
	return false, 0, false, false
}
