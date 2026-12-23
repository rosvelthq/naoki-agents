package threadturn

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/output"
)

func TestFailureNotice(t *testing.T) {
	if got := FailureNotice(fmt.Errorf("turn: %w", appvars.ErrModelNotPriced)); !strings.Contains(got, "request was not sent") {
		t.Fatalf("pricing notice = %q", got)
	}
	byok := fmt.Errorf("turn: %w", &llmcredential.RejectedError{Provider: "openai", Label: "Prod key", Err: output.ErrLLMUnauthorized})
	got := FailureNotice(byok)
	if !strings.Contains(got, "OpenAI key \"Prod key\" was rejected") || !strings.Contains(got, "Settings → LLM keys") {
		t.Fatalf("notice = %q", got)
	}
	if FailureNotice(errors.New("upstream 500")) != "" || FailureNotice(nil) != "" {
		t.Fatal("only failures the user can fix get a notice")
	}
	if !strings.Contains(ContextTooLongNotice, "too long for the model's context window") {
		t.Fatalf("context notice = %q", ContextTooLongNotice)
	}
	if ProviderNotConfiguredNotice != "The model for this conversation has no key on this workspace. An admin can add one in Settings → LLM keys or choose another default in Settings → Models." {
		t.Fatalf("provider notice = %q", ProviderNotConfiguredNotice)
	}
}
