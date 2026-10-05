package library

import (
	"strings"

	"naokiagents/service/core/ports/output"
)

func toolResultCallID(role output.LLMMessageRole) (string, bool) {
	const prefix = "tool:"
	s := string(role)
	if !strings.HasPrefix(s, prefix) || len(s) <= len(prefix) {
		return "", false
	}
	return s[len(prefix):], true
}

func estimateTokens(msg output.LLMMessage) int {
	n := len(msg.Content)/4 + 1
	for _, part := range msg.ContentParts {
		switch part.Type {
		case "image":
			// Rough input-token stand-in for truncation only (billing uses provider usage).
			n += (len(part.ImageB64) + len(part.ImageURL) + len(part.MediaType)) / 4
			if n < 1 {
				n = 1
			}
		default:
			n += len(part.Text) / 4
		}
	}
	for _, tc := range msg.ToolCalls {
		n += len(tc.Name)/4 + len(tc.Arguments)/4 + 2
	}
	return n
}

// TruncateByTokens drops the oldest tool-aware groups until the estimate fits.
func TruncateByTokens(msgs []output.LLMMessage, maxTokens int) []output.LLMMessage {
	if maxTokens <= 0 || len(msgs) == 0 {
		return msgs
	}
	groups := groupToolAware(msgs)
	total := 0
	start := len(groups)
	for i := len(groups) - 1; i >= 0; i-- {
		gTokens := 0
		for _, m := range groups[i] {
			gTokens += estimateTokens(m)
		}
		if total+gTokens > maxTokens && start < len(groups) {
			break
		}
		total += gTokens
		start = i
	}
	if start >= len(groups) {
		start = len(groups) - 1
	}
	var out []output.LLMMessage
	for _, g := range groups[start:] {
		out = append(out, g...)
	}
	return out
}

func groupToolAware(msgs []output.LLMMessage) [][]output.LLMMessage {
	var groups [][]output.LLMMessage
	for i := 0; i < len(msgs); {
		m := msgs[i]
		if m.Role == output.LLMRoleAssistant && len(m.ToolCalls) > 0 {
			g := []output.LLMMessage{m}
			i++
			needed := make(map[string]struct{}, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				if id := strings.TrimSpace(tc.ID); id != "" {
					needed[id] = struct{}{}
				}
			}
			for i < len(msgs) && len(needed) > 0 {
				id, ok := toolResultCallID(msgs[i].Role)
				if !ok {
					break
				}
				g = append(g, msgs[i])
				delete(needed, id)
				i++
			}
			groups = append(groups, g)
			continue
		}
		if _, ok := toolResultCallID(m.Role); ok {
			groups = append(groups, []output.LLMMessage{m})
			i++
			continue
		}
		groups = append(groups, []output.LLMMessage{m})
		i++
	}
	return groups
}
