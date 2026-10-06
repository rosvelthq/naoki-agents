package sessionagent

import (
	"encoding/json"
	"strings"

	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// finishedPreviewMaxRunes keeps a large file read or log from flooding the stream.
const finishedPreviewMaxRunes = 8000

// finishedPreview is the tool_call_finished frame's preview: the real tool
// output, like the floating assistant sends. The short human summary is only
// the fallback for tools that return no content.
func finishedPreview(out agentloopsvc.ToolOutput) string {
	if strings.TrimSpace(out.Content) != "" {
		if r := []rune(out.Content); len(r) > finishedPreviewMaxRunes {
			return string(r[:finishedPreviewMaxRunes]) + "…"
		}
		return out.Content
	}
	return out.ToHumanString()
}

// toolCallStatus maps loop tool results to UI/SSE status.
// Shell JSON may report exit 0 while stderr shows bind failures — treat as error.
func toolCallStatus(content string, err error) string {
	if err != nil {
		return "error"
	}
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "ok"
	}
	var payload struct {
		OK         *bool  `json:"ok"`
		Exit       *int   `json:"exit"`
		Stdout     string `json:"stdout"`
		Stderr     string `json:"stderr"`
		DoNotRetry *bool  `json:"do_not_retry"`
		LastError  string `json:"last_error"`
	}
	if json.Unmarshal([]byte(trimmed), &payload) == nil && (payload.OK != nil || payload.Exit != nil || payload.LastError != "" || payload.DoNotRetry != nil) {
		if payload.OK != nil && !*payload.OK {
			return "error"
		}
		if payload.DoNotRetry != nil && *payload.DoNotRetry {
			return "error"
		}
		exit := 0
		if payload.Exit != nil {
			exit = *payload.Exit
		}
		if shellrun.CommandLooksFailed(exit, payload.Stdout, payload.Stderr) {
			return "error"
		}
		if payload.OK != nil && *payload.OK {
			return "ok"
		}
	}
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "tool error:"),
		strings.Contains(lower, "unknown tool:"),
		strings.Contains(lower, "unknown workspace"),
		strings.Contains(lower, "missing required `workspace`"),
		strings.Contains(lower, "provision failed"),
		strings.Contains(lower, "timed out waiting for environment"),
		strings.Contains(lower, "environment error"),
		strings.Contains(lower, `"ok":false`),
		strings.Contains(lower, `"ok": false`):
		return "error"
	}
	return "ok"
}
