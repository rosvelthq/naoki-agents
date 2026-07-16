package messageappend

import (
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// ToolPreviewer produces a UI-safe summary for one tool call (ToHumanString).
type ToolPreviewer interface {
	ToHumanString(call output.LLMToolCall) string
}

// Builder tracks call id → name/preview across one agent turn so tool_result
// rows can set tool_name and assistant rows get ToHuman previews.
type Builder struct {
	tools    map[string]ToolPreviewer
	names    map[string]string
	previews map[string]string
}

// New indexes tools by schema name.
func New(tools map[string]ToolPreviewer) *Builder {
	return &Builder{
		tools:    tools,
		names:    make(map[string]string),
		previews: make(map[string]string),
	}
}

// Observe records name/preview for an assistant tool_calls message.
func (b *Builder) Observe(msg output.LLMMessage) {
	if b == nil || msg.Role != output.LLMRoleAssistant {
		return
	}
	for _, tc := range msg.ToolCalls {
		id := strings.TrimSpace(tc.ID)
		if id == "" {
			continue
		}
		b.names[id] = tc.Name
		preview := tc.Name
		if t := b.tools[tc.Name]; t != nil {
			if p := strings.TrimSpace(t.ToHumanString(tc)); p != "" {
				preview = p
			}
		}
		b.previews[id] = preview
	}
}

// Meta returns encode enrichment for this append (copies current maps).
func (b *Builder) Meta(resultHuman string) interfaces.MessageAppendMeta {
	if b == nil {
		return interfaces.MessageAppendMeta{ResultHuman: resultHuman}
	}
	names := make(map[string]string, len(b.names))
	previews := make(map[string]string, len(b.previews))
	for k, v := range b.names {
		names[k] = v
	}
	for k, v := range b.previews {
		previews[k] = v
	}
	return interfaces.MessageAppendMeta{
		ResultHuman:     resultHuman,
		NameByCallID:    names,
		PreviewByCallID: previews,
	}
}
