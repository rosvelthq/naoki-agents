package chat

// Message is a single chat message with multi-part content.
// Parts can be text, tool_use (assistant), or tool_result (user).
type Message struct {
	Role  string `json:"role"`
	Parts []Part `json:"parts"`
}

// TextContent returns the concatenated text from all text parts in the message.
func (m *Message) TextContent() string {
	var text string
	for _, p := range m.Parts {
		if p.Type == "text" {
			text += p.Text
		}
	}
	return text
}

// ContextManager holds conversation and tool results for the agent loop.
type ContextManager struct {
	messages []Message
	system   string
}

// NewContextManager creates a context with the given system prompt and initial user task.
func NewContextManager(systemPrompt, userTask string) *ContextManager {
	return &ContextManager{
		system: systemPrompt,
		messages: []Message{
			{Role: "user", Parts: []Part{TextPart(userTask)}},
		},
	}
}

// AddAssistant adds a text-only assistant message (used by fallback / text-mode adapters).
func (c *ContextManager) AddAssistant(content string) {
	c.messages = append(c.messages, Message{
		Role:  "assistant",
		Parts: []Part{TextPart(content)},
	})
}

// AddResponse adds an assistant message from a structured Response (preserving tool_use parts).
func (c *ContextManager) AddResponse(resp *Response) {
	c.messages = append(c.messages, Message{
		Role:  "assistant",
		Parts: resp.Parts,
	})
}

// AddUser adds a text-only user message (e.g. error feedback, fallback tool result).
func (c *ContextManager) AddUser(content string) {
	c.messages = append(c.messages, Message{
		Role:  "user",
		Parts: []Part{TextPart(content)},
	})
}

// AddToolResults adds a user message with one or more tool_result parts.
func (c *ContextManager) AddToolResults(results []Part) {
	c.messages = append(c.messages, Message{
		Role:  "user",
		Parts: results,
	})
}

// System returns the system prompt.
func (c *ContextManager) System() string {
	return c.system
}

// Messages returns a copy of the message history.
func (c *ContextManager) Messages() []Message {
	return append([]Message(nil), c.messages...)
}
