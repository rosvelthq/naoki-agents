package chat

import "strings"

// Response is the structured output from Agent.Complete.
// It replaces the previous raw-string return and supports native tool-use APIs.
type Response struct {
	// Parts contains the content blocks returned by the model (text and/or tool_use).
	Parts []Part

	// StopReason indicates why the model stopped: "end_turn", "tool_use", "max_tokens".
	StopReason string
}

// Text returns the concatenated text from all text parts.
func (r *Response) Text() string {
	var b strings.Builder
	for _, p := range r.Parts {
		if p.Type == "text" && p.Text != "" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// HasToolUse returns true if the response contains at least one tool_use part.
func (r *Response) HasToolUse() bool {
	for _, p := range r.Parts {
		if p.Type == "tool_use" {
			return true
		}
	}
	return false
}

// ToolUseParts returns only the tool_use parts from the response.
func (r *Response) ToolUseParts() []Part {
	var out []Part
	for _, p := range r.Parts {
		if p.Type == "tool_use" {
			out = append(out, p)
		}
	}
	return out
}

// TextResponse creates a Response containing only text (used by adapters without native tool-use).
func TextResponse(text string) *Response {
	return &Response{
		Parts:      []Part{TextPart(text)},
		StopReason: "end_turn",
	}
}
