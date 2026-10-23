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

func TestBuildSystemPrompt_EndsWithReplyLanguage(t *testing.T) {
	for _, env := range []string{"", "web: running"} {
		got := strings.TrimSpace(BuildSystemPrompt(nil, env))
		if !strings.HasSuffix(got, communication.ReplyLanguage) {
			t.Fatalf("session prompt (env %q) must end with the reply-language rule:\n%s", env, got[len(got)-200:])
		}
	}
}
