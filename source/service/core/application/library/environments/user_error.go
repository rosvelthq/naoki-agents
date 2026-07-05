package environments

import (
	"strings"
)

// UserErrorSummary maps raw boot/runtime errors to short user-facing copy.
func UserErrorSummary(lastError string) string {
	raw := strings.TrimSpace(lastError)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "port is already allocated"):
		return "Published port is already in use. Destroy the previous environment or free the host port."
	case strings.Contains(lower, "setup exit"):
		return "The SETUP script failed. Check environment logs for details."
	case strings.Contains(lower, "start supervisor exit"), strings.Contains(lower, "naokifile missing workflows.scripts.run"):
		return "The RUN script failed to start. Check environment logs for details."
	case strings.Contains(lower, "enqueue boot job"):
		return "Could not queue the boot job. Try again or check the job worker."
	case strings.Contains(lower, "environment not running"):
		return "The environment is not running yet."
	default:
		return firstLine(raw)
	}
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > 240 {
		return s[:237] + "..."
	}
	return s
}
