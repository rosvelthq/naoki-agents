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
	case strings.Contains(lower, "the app (run) exited before listening"):
		return "The RUN script exited before the app started listening. Check the RUN command and environment logs."
	case strings.Contains(lower, "listens on 127.0.0.1"):
		return "The app only listens on 127.0.0.1. Bind it to 0.0.0.0 so the preview proxy can reach it."
	case strings.Contains(lower, "nothing listened on port"):
		return "The app did not listen on its declared port. Make RUN use $PORT and check IMAGE.PORTS."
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
