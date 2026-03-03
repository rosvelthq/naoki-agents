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
	messages    []Message
	system      string
	maxMessages int // 0 = unlimited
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

// WithMaxMessages configures a sliding window. After each append the manager
// trims history to at most n messages while always keeping messages[0] (the
// initial user task). n <= 0 disables the limit.
func (c *ContextManager) WithMaxMessages(n int) *ContextManager {
	c.maxMessages = n
	return c
}

// Len returns the current number of messages in the history.
func (c *ContextManager) Len() int {
	return len(c.messages)
}

// trim enforces the sliding window, keeping messages[0] and the most recent
// (maxMessages-1) messages whenever the history exceeds maxMessages.
func (c *ContextManager) trim() {
	if c.maxMessages <= 0 || len(c.messages) <= c.maxMessages {
		return
	}
	tail := c.messages[len(c.messages)-(c.maxMessages-1):]
	c.messages = append([]Message{c.messages[0]}, tail...)
}

// AddAssistant adds a text-only assistant message (used by fallback / text-mode adapters).
func (c *ContextManager) AddAssistant(content string) {
	c.messages = append(c.messages, Message{
		Role:  "assistant",
		Parts: []Part{TextPart(content)},
	})
	c.trim()
}

// AddResponse adds an assistant message from a structured Response (preserving tool_use parts).
func (c *ContextManager) AddResponse(resp *Response) {
	c.messages = append(c.messages, Message{
		Role:  "assistant",
		Parts: resp.Parts,
	})
	c.trim()
}

// AddUser adds a text-only user message (e.g. error feedback, fallback tool result).
func (c *ContextManager) AddUser(content string) {
	c.messages = append(c.messages, Message{
		Role:  "user",
		Parts: []Part{TextPart(content)},
	})
	c.trim()
}

// AddToolResults adds a user message with one or more tool_result parts.
func (c *ContextManager) AddToolResults(results []Part) {
	c.messages = append(c.messages, Message{
		Role:  "user",
		Parts: results,
	})
	c.trim()
}

// System returns the system prompt.
func (c *ContextManager) System() string {
	return c.system
}

// Messages returns a copy of the message history.
func (c *ContextManager) Messages() []Message {
	return append([]Message(nil), c.messages...)
}
