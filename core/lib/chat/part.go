package chat

// Part is a single content block in a message. Exactly one variant is active,
// determined by Type: "text", "tool_use", or "tool_result".
type Part struct {
	Type string // "text" | "tool_use" | "tool_result"

	// "text" — plain text content from the assistant or user.
	Text string

	// "tool_use" — assistant requests a tool invocation.
	ToolUseID    string
	ToolName     string
	ToolInput    map[string]interface{}

	// "tool_result" — user returns the output of a tool invocation.
	ToolResultID     string // references the ToolUseID
	ToolResultOutput string
	ToolResultError  bool
}

// TextPart creates a text content part.
func TextPart(text string) Part {
	return Part{Type: "text", Text: text}
}

// ToolUsePart creates a tool_use content part (assistant calling a tool).
func ToolUsePart(id, name string, input map[string]interface{}) Part {
	return Part{
		Type:      "tool_use",
		ToolUseID: id,
		ToolName:  name,
		ToolInput: input,
	}
}

// ToolResultPart creates a tool_result content part (user returning tool output).
// toolName is needed by some providers (Gemini uses the name to match function responses).
func ToolResultPart(toolUseID, toolName, output string, isError bool) Part {
	return Part{
		Type:             "tool_result",
		ToolResultID:     toolUseID,
		ToolName:         toolName,
		ToolResultOutput: output,
		ToolResultError:  isError,
	}
}
