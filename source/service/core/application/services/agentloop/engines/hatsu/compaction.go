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

// imageTokenEstimate is what one image is assumed to cost (opencode uses the
// same figure) until the provider reports real usage.
const imageTokenEstimate = 1_500

func (s *loopState) compactIfNeeded() {
	threshold := s.compactionThreshold()
	if threshold <= 0 || s.estimatedContextTokens() < threshold {
		return
	}
	s.elideToolResults(s.cfg.KeepRecentToolResults)
}

func (s *loopState) compactionThreshold() int {
	threshold := s.cfg.CompactionThresholdTokens
	if s.llm == nil {
		return threshold
	}
	if limit := s.llm.ModelLimits(s.cfg.Model).ContextWindow; limit > 0 {
		windowThreshold := limit * 80 / 100
		if threshold <= 0 || windowThreshold < threshold {
			threshold = windowThreshold
		}
	}
	return threshold
}

func (s *loopState) estimatedContextTokens() int {
	bytes := s.conversationBytes()
	if s.hasContextUsage {
		appended := bytes - s.lastConversationBytes
		if appended < 0 {
			appended = 0
		}
		return s.lastContextTokens + appended/4
	}
	return bytes / 4
}

func (s *loopState) recordContextUsage(usage output.LLMTokenUsage) {
	contextTokens := usage.PromptTokens + usage.CacheReadTokens + usage.CacheCreationTokens
	if contextTokens <= 0 {
		return
	}
	s.lastContextTokens = contextTokens
	s.lastConversationBytes = s.conversationBytes()
	s.hasContextUsage = true
}

func (s *loopState) elideToolResults(keep int) int {
	if keep < 0 {
		keep = 0
	}
	before := s.conversationBytes()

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
	freed := before - s.conversationBytes()
	if freed > 0 {
		// The old provider usage includes content that has just been removed.
		// Start from the compacted transcript until another response reports usage.
		s.hasContextUsage = false
	}
	return freed
}

func (s *loopState) conversationBytes() int {
	total := 0
	for _, m := range s.messages {
		total += len(m.Content) + len(m.ReasoningContent)
		for _, part := range m.ContentParts {
			if part.Type == "image" {
				// Providers bill an image by its resolution, not its payload: a
				// 300 KB screenshot is a few thousand tokens, not 75k.
				total += imageTokenEstimate * 4
				continue
			}
			total += len(part.Text)
		}
		for _, call := range m.ToolCalls {
			total += len(call.ID) + len(call.Name) + len(call.Arguments)
		}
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
