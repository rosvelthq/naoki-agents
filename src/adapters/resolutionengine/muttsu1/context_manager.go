package muttsu1

import (
	"context"
	"fmt"
	"math"
	"strings"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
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
func (cm *ContextManager) Summarize(ctx context.Context, llm output.LLMClient) error {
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

const (
	// proseTokenRatio is the average tokens per word for natural language text.
	proseTokenRatio = 1.3
	// codeTokenRatio is the average tokens per word for source code, which is
	// denser due to short identifiers, symbols, and punctuation.
	codeTokenRatio = 2.2
	// codeIndicatorThreshold is the fraction of lines that must look like code
	// (braces, semicolons, imports, etc.) before we switch to the code ratio.
	codeIndicatorThreshold = 0.25
)

func estimateTokens(content string) int64 {
	words := len(strings.Fields(content))
	ratio := proseTokenRatio

	lines := strings.Split(content, "\n")
	if len(lines) > 3 {
		codeLines := 0
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if looksLikeCode(trimmed) {
				codeLines++
			}
		}
		if float64(codeLines)/float64(len(lines)) >= codeIndicatorThreshold {
			ratio = codeTokenRatio
		}
	}

	return int64(math.Ceil(float64(words) * ratio))
}

// looksLikeCode returns true if a line has common code indicators.
func looksLikeCode(line string) bool {
	if line == "" {
		return false
	}
	for _, indicator := range []string{"{", "}", ";", "//", "/*", "*/", "import ", "func ", "def ", "class ", "return ", "if ", "for ", "const ", "var ", "let "} {
		if strings.Contains(line, indicator) {
			return true
		}
	}
	return false
}
