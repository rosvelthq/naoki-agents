package services

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/core/ports"
)

// ContextManager manages conversation history within a single agent loop run.
// It implements a hybrid approach: keeps recent messages intact, summarizes
// older messages, and preserves structured artifacts separately.
type ContextManager struct {
	messages           []ports.LLMMessage
	artifacts          []string
	keepRecentCount    int
	summarizeThreshold int
}

// NewContextManager creates a new ContextManager.
// keepRecent: number of recent messages to keep intact during summarization.
// summarizeThreshold: message count at which summarization is triggered.
func NewContextManager(keepRecent, summarizeThreshold int) *ContextManager {
	return &ContextManager{
		keepRecentCount:    keepRecent,
		summarizeThreshold: summarizeThreshold,
	}
}

// AddMessage appends a message to the conversation history.
func (cm *ContextManager) AddMessage(msg ports.LLMMessage) {
	cm.messages = append(cm.messages, msg)
}

// GetMessages returns the current conversation history.
func (cm *ContextManager) GetMessages() []ports.LLMMessage {
	out := make([]ports.LLMMessage, len(cm.messages))
	copy(out, cm.messages)
	return out
}

// MessageCount returns the number of messages in the history.
func (cm *ContextManager) MessageCount() int {
	return len(cm.messages)
}

// AddArtifact adds a structured artifact to be preserved across summarization.
func (cm *ContextManager) AddArtifact(s string) {
	cm.artifacts = append(cm.artifacts, s)
}

// ShouldSummarize returns true when the message count exceeds the threshold.
func (cm *ContextManager) ShouldSummarize() bool {
	return len(cm.messages) >= cm.summarizeThreshold
}

// Summarize compresses older messages into a summary using the LLM,
// keeping the last N messages intact and preserving artifacts.
func (cm *ContextManager) Summarize(ctx context.Context, llm ports.LLMClient) error {
	if len(cm.messages) <= cm.keepRecentCount {
		return nil
	}

	// Split messages: older ones to summarize, recent ones to keep
	splitIdx := len(cm.messages) - cm.keepRecentCount
	olderMessages := cm.messages[:splitIdx]
	recentMessages := cm.messages[splitIdx:]

	// Build the summarization prompt
	var sb strings.Builder
	sb.WriteString("Summarize the following conversation history concisely. ")
	sb.WriteString("Preserve key information: decisions made, tool results, findings, and any errors encountered.\n\n")

	for _, msg := range olderMessages {
		sb.WriteString(fmt.Sprintf("[%s]: %s\n", msg.Role, msg.Content))
	}

	if len(cm.artifacts) > 0 {
		sb.WriteString("\nPreserved artifacts:\n")
		for _, a := range cm.artifacts {
			sb.WriteString("- " + a + "\n")
		}
	}

	summarizeMessages := []ports.LLMMessage{
		{Role: ports.RoleUser, Content: sb.String()},
	}

	resp, err := llm.SendMessage(ctx, summarizeMessages, nil, ports.LLMOptions{})
	if err != nil {
		return fmt.Errorf("summarize conversation: %w", err)
	}

	// Rebuild messages: summary as first user message, then recent messages
	summaryMsg := ports.LLMMessage{
		Role:    ports.RoleUser,
		Content: "[Previous conversation summary]\n" + resp.Content,
	}

	newMessages := make([]ports.LLMMessage, 0, 1+len(recentMessages))
	newMessages = append(newMessages, summaryMsg)
	newMessages = append(newMessages, recentMessages...)
	cm.messages = newMessages

	return nil
}
