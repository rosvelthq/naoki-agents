package services

import (
	"context"
	"fmt"
	"math"
	"strings"

	"naokiagents/core/ports"
)

// ContextManager manages the conversation history within a single agent loop run.
// It implements the hybrid summarization approach: keep last N messages intact,
// summarize everything before that, and preserve structured artifacts separately.
type ContextManager struct {
	systemMessage  *ports.LLMMessage
	messages       []ports.LLMMessage // non-system messages
	keepRecentN    int
	maxMessages    int
	artifacts      []string
	tokenEstimate  int64
	tokenThreshold int64
}

func NewContextManager(keepRecentN, maxMessages int, tokenThreshold int64) *ContextManager {
	return &ContextManager{
		keepRecentN:    keepRecentN,
		maxMessages:    maxMessages,
		tokenThreshold: tokenThreshold,
	}
}

func (cm *ContextManager) AddMessage(msg ports.LLMMessage) {
	if msg.Role == ports.RoleSystem {
		cm.systemMessage = &msg
		return
	}
	cm.messages = append(cm.messages, msg)
	cm.tokenEstimate += estimateTokens(msg.Content)
}

func (cm *ContextManager) GetMessages() []ports.LLMMessage {
	var all []ports.LLMMessage
	if cm.systemMessage != nil {
		sys := *cm.systemMessage
		if len(cm.artifacts) > 0 {
			sys.Content += "\n\n--- Active Artifacts ---\n"
			for _, a := range cm.artifacts {
				sys.Content += a + "\n"
			}
		}
		all = append(all, sys)
	}
	return append(all, cm.messages...)
}

func (cm *ContextManager) AddArtifact(artifact string) {
	cm.artifacts = append(cm.artifacts, artifact)
}

func (cm *ContextManager) ShouldSummarize() bool {
	return len(cm.messages) > cm.maxMessages || cm.tokenEstimate > cm.tokenThreshold
}

// Summarize compresses older messages while keeping the last N intact
// and preserving structured artifacts. Uses the LLM to create the summary.
func (cm *ContextManager) Summarize(ctx context.Context, llm ports.LLMClient) error {
	if len(cm.messages) <= cm.keepRecentN {
		return nil
	}

	boundary := len(cm.messages) - cm.keepRecentN
	olderMessages := cm.messages[:boundary]
	recentMessages := cm.messages[boundary:]

	summaryPrompt := "Summarize the following conversation history concisely. " +
		"Preserve key decisions, tool outputs, and important context. " +
		"Output only the summary.\n\n"
	for _, msg := range olderMessages {
		summaryPrompt += fmt.Sprintf("[%s]: %s\n", msg.Role, msg.Content)
	}

	resp, err := llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleUser, Content: summaryPrompt},
	}, nil, ports.LLMOptions{})
	if err != nil {
		return fmt.Errorf("summarize context: %w", err)
	}

	summaryContent := resp.Content
	if len(cm.artifacts) > 0 {
		summaryContent += "\n\n--- Preserved Artifacts ---\n"
		for _, a := range cm.artifacts {
			summaryContent += a + "\n"
		}
	}

	cm.messages = append(
		[]ports.LLMMessage{{Role: ports.RoleAssistant, Content: summaryContent}},
		recentMessages...,
	)

	cm.tokenEstimate = estimateTokens(summaryContent)
	for _, msg := range recentMessages {
		cm.tokenEstimate += estimateTokens(msg.Content)
	}

	return nil
}

// wordsToTokenRatio is a heuristic multiplier for estimating token count from word count.
// English text averages ~1.3 tokens per word across common LLM tokenizers.
const wordsToTokenRatio = 1.3

func estimateTokens(content string) int64 {
	words := len(strings.Fields(content))
	return int64(math.Ceil(float64(words) * wordsToTokenRatio))
}
