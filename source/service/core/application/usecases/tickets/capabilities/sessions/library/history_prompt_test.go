package library_test

import (
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

func TestSystemPrompt_ChatAsTicketNotAssistantPM(t *testing.T) {
	p := sendlib.SystemPrompt
	for _, want := range []string{
		"chat-as-ticket",
		"IS the work unit",
		"Do not manage other projects",
		// Planning does not boot an environment — and the repo-inspection and
		// unknown-workspace rules must not steer it back into one.
		"Planning mode — no workspace",
		"do NOT call naoki_enable_workspace",
		"do not call list_dir / read_file / shell_run",
		"if you are still planning, leave it off",
		// Authoring authority is bounded by the session's own project.
		"What you may author",
		"naoki_update_ticket with no ticket_id",
		"Tickets outside this project are refused",
		"Deleting tickets is not yours",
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
		// Agent and skill tools are not on the session surface.
		"naoki_create_agent",
		"naoki_create_skill",
	} {
		if strings.Contains(p, avoid) {
			t.Errorf("SystemPrompt must not contain assistant-PM framing %q", avoid)
		}
	}
}

func TestBuildSystemPrompt_IncludesReposAndEnvironment(t *testing.T) {
	p := sendlib.BuildSystemPrompt(
		[]string{`acme/next-app (branch main, workspace name usually "next-app")`},
		"entry_preview_url=http://8080--env.naoki.localhost:8080",
	)
	if !strings.Contains(p, "acme/next-app") {
		t.Fatalf("missing repo context: %s", p)
	}
	if !strings.Contains(p, "entry_preview_url=") {
		t.Fatalf("missing environment block: %s", p)
	}
}

// A request to change something is the go-ahead. The planning section used to
// read as the default posture, so plain work requests came back as plans; these
// assertions pin the bias toward acting in the turn the user asked.
func TestSystemPrompt_ActsOnRequestsInsteadOfPlanningThem(t *testing.T) {
	p := sendlib.SystemPrompt
	for _, want := range []string{
		"Do what was asked, in the turn it was asked",
		"A request to change something IS the go-ahead",
		"Do not answer with a plan and wait",
		"Ask only what actually blocks the edit",
		"is a failure",
		// Planning must stay opt-in.
		"Planning is the exception, not the default posture",
		"Enter it only when the user explicitly asks for it",
		"A request phrased as work to do is not a request to plan it",
		// A bare "ok" after a plan resumes the work, it does not restart the interview.
		`including a plain "ok"`,
		"do not ask them to confirm a second time",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
	// The old wording made any mention of design or scope open planning mode.
	if strings.Contains(p, `When the user asks to plan, design, scope, estimate, or "think first"`) {
		t.Error("SystemPrompt still opens planning mode on any design/scope mention")
	}
}
