package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/communication"
)

func TestBuildSystemPrompt_TalksPlainlyByDefault(t *testing.T) {
	if got := BuildSystemPrompt(nil, ""); !strings.Contains(got, communication.PlainLanguage) {
		t.Fatal("session prompt lacks the plain-language guidance")
	}
}
