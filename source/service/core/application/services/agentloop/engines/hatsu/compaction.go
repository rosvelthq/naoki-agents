package hatsu

import (
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

const (
	elidedNotice       = "[earlier tool output elided to conserve context]"
	updatePlanToolName = "update_plan"
)

const compactedMarkerLen = len(elidedNotice) + 40

func (s *loopState) compactIfNeeded() {
	if s.cfg.CompactionThresholdBytes <= 0 || s.conversationBytes() < s.cfg.CompactionThresholdBytes {
		return
	}
	keep := s.cfg.KeepRecentToolResults
	if keep < 0 {
		keep = 0
	}

	var toolIdx []int
	for i, m := range s.messages {
		if isToolResult(m.Role) {
			toolIdx = append(toolIdx, i)
		}
	}

	cutoff := len(toolIdx) - keep
	for n := 0; n < cutoff; n++ {
		i := toolIdx[n]
		if s.isPinnedToolResult(s.messages[i]) {
			continue
		}
		if len(s.messages[i].Content) <= compactedMarkerLen {
			continue // already compact — keep the prefix stable
		}
		s.messages[i].Content = elide(s.messages[i].Content)
	}
}

func (s *loopState) conversationBytes() int {
	total := 0
	for _, m := range s.messages {
		total += len(m.Content) + len(m.ReasoningContent)
	}
	return total
}

func isToolResult(role output.LLMMessageRole) bool {
	return strings.HasPrefix(string(role), "tool:")
}

func (s *loopState) isPinnedToolResult(m output.LLMMessage) bool {
	if s.latestUpdatePlanCallID == "" {
		return false
	}
	return m.Role == toolResultRole(s.latestUpdatePlanCallID)
}

func elide(content string) string {
	return fmt.Sprintf("%s (was %d bytes)", elidedNotice, len(content))
}
