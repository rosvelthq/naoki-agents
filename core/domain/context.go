package domain

import "encoding/json"

// Message is a single chat message (user or assistant).
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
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
			{Role: "user", Content: userTask},
		},
	}
}

// AddAssistant adds the model's reply to context.
func (c *ContextManager) AddAssistant(content string) {
	c.messages = append(c.messages, Message{Role: "assistant", Content: content})
}

// AddUser adds a user message (e.g. tool result) to context.
func (c *ContextManager) AddUser(content string) {
	c.messages = append(c.messages, Message{Role: "user", Content: content})
}

// System returns the system prompt.
func (c *ContextManager) System() string {
	return c.system
}

// Messages returns a copy of the message history for the API.
func (c *ContextManager) Messages() []Message {
	return append([]Message(nil), c.messages...)
}

// BuildRequestBody returns the payload for the Messages API (used by adapters).
func (c *ContextManager) BuildRequestBody(model string, maxTokens int) ([]byte, error) {
	body := map[string]interface{}{
		"model":      model,
		"max_tokens": maxTokens,
		"system":     c.system,
		"messages":   c.messages,
	}
	return json.Marshal(body)
}
