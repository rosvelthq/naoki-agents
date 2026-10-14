package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestEstimateTokens_ImageUsesFixedCost(t *testing.T) {
	msg := output.LLMMessage{ContentParts: []output.LLMContentPart{{
		Type: "image", ImageB64: strings.Repeat("x", 300_000),
	}}}
	if got, want := estimateTokens(msg), imageTokenEstimate+1; got != want {
		t.Fatalf("estimateTokens = %d, want %d", got, want)
	}
}

func TestTruncateByTokens_ElidesToolOutputBeforeDroppingMessages(t *testing.T) {
	msgs := []output.LLMMessage{{Role: output.LLMRoleUser, Content: "first user"}}
	for i := 0; i < 9; i++ {
		content := "ok"
		if i == 0 {
			content = strings.Repeat("x", 10_000)
		}
		msgs = append(msgs,
			output.LLMMessage{Role: output.LLMRoleUser, Content: "user message"},
			output.LLMMessage{Role: output.LLMMessageRole("tool:call" + string(rune('a'+i))), Content: content},
		)
	}

	got := TruncateByTokens(msgs, 100)
	if len(got) != len(msgs) {
		t.Fatalf("len = %d, want %d; old tool output should make every user message fit", len(got), len(msgs))
	}
	if !strings.HasPrefix(got[2].Content, elidedToolNotice) {
		t.Fatalf("old tool result = %q, want elision notice", got[2].Content)
	}
	for i, msg := range got {
		if msg.Role == output.LLMRoleUser && msg.Content != msgs[i].Content {
			t.Fatalf("user message at %d changed from %q to %q", i, msgs[i].Content, msg.Content)
		}
	}
}
