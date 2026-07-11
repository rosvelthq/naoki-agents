package library_test

import (
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
)

func TestSystemPrompt_ChatAsTicketNotAssistantPM(t *testing.T) {
	p := sendlib.SystemPrompt
	for _, want := range []string{
		"chat-as-ticket",
		"IS the work unit",
		"Do not search, list, create, or manage other tickets",
		"naoki_enable_workspace",
		"write_file",
		"NEVER tell the user to open http://localhost",
		"protected environment URL",
		"container_port",
		"do_not_retry",
		"unknown workspace",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
	for _, avoid := range []string{
		"helping the user work on a project ticket",
		"ask clarifying questions",
	} {
		if strings.Contains(p, avoid) {
			t.Errorf("SystemPrompt must not contain assistant-PM framing %q", avoid)
		}
	}
}

func TestBuildSystemPrompt_IncludesReposAndEnvironment(t *testing.T) {
	p := sendlib.BuildSystemPrompt(
		[]string{`acme/next-app (branch main, workspace name usually "next-app")`},
		"entry_preview_url=http://8080--env.environments.localhost:8080",
	)
	if !strings.Contains(p, "acme/next-app") {
		t.Fatalf("missing repo context: %s", p)
	}
	if !strings.Contains(p, "entry_preview_url=") {
		t.Fatalf("missing environment block: %s", p)
	}
}
