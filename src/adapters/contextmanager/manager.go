package contextmanager

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
)

var _ ports.ContextManager = (*Manager)(nil)

// Config controls compaction behaviour.
type Config struct {
	KeepRecentN     int     // messages to protect from compaction (default: 10)
	MaxMessages     int     // message-count trigger for compaction (default: 50)
	TokenBudget     int64   // hard token budget for the conversation
	SoftBudgetRatio float64 // fraction of TokenBudget that triggers compaction (default: 0.80)
	MaxCompactions  int     // max compaction calls per conversation (default: 3)
}

// DefaultConfig returns sensible defaults.
func DefaultConfig(tokenBudget int64) Config {
	return Config{
		KeepRecentN:     10,
		MaxMessages:     50,
		TokenBudget:     tokenBudget,
		SoftBudgetRatio: 0.80,
		MaxCompactions:  3,
	}
}

// Manager implements ports.ContextManager. It tracks conversation history,
// estimates token usage, and compacts older messages via LLM summarisation
// when the soft budget is exceeded.
type Manager struct {
	llm  ports.LLMClient
	cfg  Config
	opts ports.LLMOptions // LLM options for summarisation calls

	systemMessage *ports.LLMMessage
	messages      []ports.LLMMessage // non-system messages

	tokensUsed      int64 // current estimate
	apiTokensSet    bool  // true once RecordUsage has been called
	compactionCount int
}

// NewManager creates a ContextManager backed by the given LLM client.
func NewManager(llm ports.LLMClient, cfg Config, opts ports.LLMOptions) *Manager {
	if cfg.KeepRecentN <= 0 {
		cfg.KeepRecentN = 10
	}
	if cfg.MaxMessages <= 0 {
		cfg.MaxMessages = 50
	}
	if cfg.SoftBudgetRatio <= 0 || cfg.SoftBudgetRatio >= 1 {
		cfg.SoftBudgetRatio = 0.80
	}
	if cfg.MaxCompactions <= 0 {
		cfg.MaxCompactions = 3
	}
	return &Manager{
		llm:  llm,
		cfg:  cfg,
		opts: opts,
	}
}

// AddMessage appends a message to the conversation history.
func (m *Manager) AddMessage(msg ports.LLMMessage) {
	if msg.Role == ports.RoleSystem {
		m.systemMessage = &msg
		if !m.apiTokensSet {
			m.tokensUsed += EstimateTokens(msg.Content)
		}
		return
	}
	m.messages = append(m.messages, msg)
	if !m.apiTokensSet {
		m.tokensUsed += EstimateTokens(msg.Content)
	}
}

// AddToolResult appends a tool-result message, tagged as an artifact
// so it survives compaction.
func (m *Manager) AddToolResult(msg ports.LLMMessage) {
	msg.IsArtifact = true
	m.messages = append(m.messages, msg)
	if !m.apiTokensSet {
		m.tokensUsed += EstimateTokens(msg.Content)
	}
}

// RecordUsage updates the token counter with actual API-reported usage.
// This replaces the fallback estimate with authoritative numbers.
func (m *Manager) RecordUsage(usage ports.TokenUsage) {
	m.tokensUsed = int64(usage.TotalTokens)
	m.apiTokensSet = true
}

// Messages returns the current conversation including the system message.
func (m *Manager) Messages() []ports.LLMMessage {
	var all []ports.LLMMessage
	if m.systemMessage != nil {
		all = append(all, *m.systemMessage)
	}
	return append(all, m.messages...)
}

// ShouldCompact reports whether the conversation exceeds the soft budget.
func (m *Manager) ShouldCompact() bool {
	if m.compactionCount >= m.cfg.MaxCompactions {
		return false
	}
	softLimit := int64(float64(m.cfg.TokenBudget) * m.cfg.SoftBudgetRatio)
	return m.tokensUsed > softLimit || len(m.messages) > m.cfg.MaxMessages
}

// Compact summarises older messages via the LLM and trims the history.
// All older messages (including tool results) are fed into the summary.
// Tool-result messages are NOT preserved individually — doing so would
// orphan them from their parent assistant tool_calls message, which the
// API rejects ("Messages with role 'tool' must be a response to a
// preceding message with 'tool_calls'").
func (m *Manager) Compact(ctx context.Context) error {
	if len(m.messages) <= m.cfg.KeepRecentN {
		return nil // nothing to compact
	}

	boundary := len(m.messages) - m.cfg.KeepRecentN
	olderMessages := m.messages[:boundary]
	recentMessages := make([]ports.LLMMessage, len(m.messages[boundary:]))
	copy(recentMessages, m.messages[boundary:])

	// Ensure the recent set starts with a valid message sequence.
	// Strip any leading tool-result messages whose parent assistant
	// message (with tool_calls) was in the older set and will be
	// summarised away.
	recentMessages = dropLeadingOrphanToolMessages(recentMessages)

	if len(olderMessages) == 0 {
		return nil // nothing to summarise
	}

	// Build summary prompt from all older messages.
	summaryPrompt := "Summarize the following conversation history concisely. " +
		"Preserve key decisions, open questions, file paths, and code references. " +
		"Output only the summary.\n\n"
	for _, msg := range olderMessages {
		summaryPrompt += fmt.Sprintf("[%s]: %s\n", msg.Role, msg.Content)
	}

	resp, err := m.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleUser, Content: summaryPrompt},
	}, nil, m.opts)
	if err != nil {
		return fmt.Errorf("compact context: %w", err)
	}

	// Replace history: summary + recent.
	m.messages = append(
		[]ports.LLMMessage{{Role: ports.RoleAssistant, Content: resp.Content}},
		recentMessages...,
	)

	// Re-estimate tokens from the new shorter history.
	m.tokensUsed = 0
	if m.systemMessage != nil {
		m.tokensUsed += EstimateTokens(m.systemMessage.Content)
	}
	for _, msg := range m.messages {
		m.tokensUsed += EstimateTokens(msg.Content)
	}
	m.apiTokensSet = false // reset so next API call re-calibrates

	m.compactionCount++
	return nil
}

// TokensUsed returns the current token estimate.
func (m *Manager) TokensUsed() int64 {
	return m.tokensUsed
}

// CompactionCount returns how many times Compact has been called.
func (m *Manager) CompactionCount() int {
	return m.compactionCount
}

// dropLeadingOrphanToolMessages removes tool-result messages from the
// front of the slice that would be orphaned (no preceding assistant
// message with tool_calls). This can happen when the keep-recent
// boundary falls in the middle of a tool-call turn.
func dropLeadingOrphanToolMessages(msgs []ports.LLMMessage) []ports.LLMMessage {
	i := 0
	for i < len(msgs) && msgs[i].Role == ports.RoleTool {
		i++
	}
	return msgs[i:]
}
