package library

import (
	"strings"

	"naokiagents/service/core/ports/output"
)

// ToolRoundJournal buffers an assistant tool_calls message until every tool
// result for that round is available, then flushes the round as one unit.
// This keeps the persisted flat history LLM-valid even if the turn is
// cancelled mid-batch.
type ToolRoundJournal struct {
	assistant *output.LLMMessage
	needed    map[string]struct{}
	order     []string
	results   map[string]output.LLMMessage
}

// Push accepts one conversation append. ready is the messages that must be
// persisted now (may be empty while a tool round is still open).
func (j *ToolRoundJournal) Push(msg output.LLMMessage) (ready []output.LLMMessage) {
	if j == nil {
		return []output.LLMMessage{msg}
	}
	if id, ok := toolResultCallID(msg.Role); ok {
		if j.assistant == nil {
			// Orphan tool result — do not persist (would break providers).
			return nil
		}
		if _, want := j.needed[id]; !want {
			return nil
		}
		if j.results == nil {
			j.results = make(map[string]output.LLMMessage)
		}
		j.results[id] = msg
		delete(j.needed, id)
		if len(j.needed) > 0 {
			return nil
		}
		return j.flushComplete()
	}

	if msg.Role == output.LLMRoleAssistant && len(msg.ToolCalls) > 0 {
		var out []output.LLMMessage
		if j.assistant != nil {
			out = append(out, j.sealIncomplete()...)
		}
		j.start(msg)
		return out
	}

	var out []output.LLMMessage
	if j.assistant != nil {
		out = append(out, j.sealIncomplete()...)
	}
	out = append(out, msg)
	return out
}

// TakeOpenAssistant returns a buffered assistant tool_calls row without
// synthesizing missing tool results (used for StopAwaitingUser / HITL pause).
func (j *ToolRoundJournal) TakeOpenAssistant() []output.LLMMessage {
	if j == nil || j.assistant == nil {
		return nil
	}
	out := []output.LLMMessage{*j.assistant}
	j.reset()
	return out
}

// Seal closes any open tool round (synthesizing missing results) and returns
// rows to persist. Safe to call when idle.
func (j *ToolRoundJournal) Seal() []output.LLMMessage {
	if j == nil || j.assistant == nil {
		return nil
	}
	return j.sealIncomplete()
}

func (j *ToolRoundJournal) start(msg output.LLMMessage) {
	cp := msg
	j.assistant = &cp
	j.needed = make(map[string]struct{})
	j.order = nil
	j.results = make(map[string]output.LLMMessage)
	for _, tc := range msg.ToolCalls {
		id := strings.TrimSpace(tc.ID)
		if id == "" {
			continue
		}
		if _, exists := j.needed[id]; exists {
			continue
		}
		j.needed[id] = struct{}{}
		j.order = append(j.order, id)
	}
	if len(j.needed) == 0 {
		// Degenerate assistant tool_calls with no ids — flush immediately.
		j.assistant = nil
	}
}

func (j *ToolRoundJournal) flushComplete() []output.LLMMessage {
	out := make([]output.LLMMessage, 0, 1+len(j.order))
	out = append(out, *j.assistant)
	for _, id := range j.order {
		out = append(out, j.results[id])
	}
	j.reset()
	return out
}

func (j *ToolRoundJournal) sealIncomplete() []output.LLMMessage {
	out := make([]output.LLMMessage, 0, 1+len(j.order))
	out = append(out, *j.assistant)
	for _, id := range j.order {
		if msg, ok := j.results[id]; ok {
			out = append(out, msg)
			continue
		}
		out = append(out, output.LLMMessage{
			Role:    output.LLMMessageRole("tool:" + id),
			Content: `{"ok":false,"error":"tool round sealed incomplete (turn interrupted before tool finished)"}`,
		})
	}
	j.reset()
	return out
}

func (j *ToolRoundJournal) reset() {
	j.assistant = nil
	j.needed = nil
	j.order = nil
	j.results = nil
}
