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

// RepairToolHistory ensures every assistant tool_calls message is followed by a
// tool result for each call id. DeepSeek/OpenAI reject a request where an
// assistant tool_calls message is not immediately answered, returning
// "An assistant message with 'tool_calls' must be followed by tool messages".
//
// The stored chat thread can violate this in two ways: a HITL turn that ended
// on naoki_ask_user (the loop intentionally leaves the tool_call open so the
// user's next message fills it), and a turn interrupted between persisting the
// assistant message and its tool results (crash / lease timeout). Both leave a
// dangling assistant tool_calls that breaks the *next* turn's first LLM call.
//
// Results that appear later in the thread (a HITL answer after intervening user
// prose) are pulled forward next to their tool_calls. Still-missing results get
// a synthetic failure payload, and orphan tool results (no matching call) are
// dropped. Apply this AFTER truncation so token-trimming cannot reintroduce
// orphans.
func RepairToolHistory(msgs []output.LLMMessage) []output.LLMMessage {
	if len(msgs) == 0 {
		return msgs
	}

	// First occurrence of each tool result — may sit after intervening prose.
	resultAt := make(map[string]int, len(msgs))
	for i, m := range msgs {
		id, ok := toolResultCallID(m.Role)
		if !ok {
			continue
		}
		if _, seen := resultAt[id]; !seen {
			resultAt[id] = i
		}
	}
	usedResult := make(map[int]struct{}, len(resultAt))

	out := make([]output.LLMMessage, 0, len(msgs)+4)
	for i := 0; i < len(msgs); {
		m := msgs[i]
		if _, ok := toolResultCallID(m.Role); ok {
			// Consumed when attached to an assistant round, or dropped as orphan.
			i++
			continue
		}
		if m.Role == output.LLMRoleAssistant && len(m.ToolCalls) > 0 {
			out = append(out, m)
			i++
			needed := make(map[string]struct{}, len(m.ToolCalls))
			order := make([]string, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				id := strings.TrimSpace(tc.ID)
				if id == "" {
					continue
				}
				if _, dup := needed[id]; dup {
					continue
				}
				needed[id] = struct{}{}
				order = append(order, id)
			}
			// Prefer contiguous tool results immediately after the assistant row.
			for i < len(msgs) {
				id, ok := toolResultCallID(msgs[i].Role)
				if !ok {
					break
				}
				if _, want := needed[id]; want {
					out = append(out, msgs[i])
					delete(needed, id)
					usedResult[i] = struct{}{}
				}
				i++
			}
			// Reclaim non-contiguous results (HITL answers after user noise).
			for _, id := range order {
				if _, missing := needed[id]; !missing {
					continue
				}
				j, ok := resultAt[id]
				if !ok {
					continue
				}
				if _, used := usedResult[j]; used {
					continue
				}
				out = append(out, msgs[j])
				delete(needed, id)
				usedResult[j] = struct{}{}
			}
			for _, id := range order {
				if _, missing := needed[id]; !missing {
					continue
				}
				out = append(out, output.LLMMessage{
					Role:    output.LLMMessageRole("tool:" + id),
					Content: `{"ok":false,"error":"missing tool result in chat history (interrupted turn)"}`,
				})
			}
			continue
		}
		out = append(out, m)
		i++
	}
	return out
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
