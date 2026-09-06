package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	"naokiagents/service/core/domain/ticket"
)

func TestExecutionPrompt_IncludesEvaluationSummary(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "Fix bug", Description: "details"}
	conv := BuildExecutionConversation(tk, "Step 1: add tests\nStep 2: ship", nil)
	if len(conv) != 2 {
		t.Fatalf("conversation len=%d, want system+user kickoff", len(conv))
	}
	if !strings.Contains(conv[0].Content, "Implementation plan (from evaluation)") {
		t.Fatal("missing evaluation section")
	}
	if !strings.Contains(conv[0].Content, "Step 1: add tests") {
		t.Fatal("missing summary text")
	}
	if conv[1].Role != "user" || !strings.Contains(conv[1].Content, "Begin implementing") {
		t.Fatalf("missing user kickoff: %+v", conv[1])
	}
}

func TestExecutionPrompt_ContainsProactiveTools(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "t-1",
		Name:        "Fix auth bug",
		Description: "The login endpoint returns 500.",
		Purpose:     ticket.PurposeImplementation,
	}
	conv := BuildExecutionConversation(tk, "", nil)
	if len(conv) == 0 {
		t.Fatal("conversation is empty")
	}
	system := conv[0].Content

	tools := []string{"ask_clarification", "report_blocked", "report_problem"}
	for _, tool := range tools {
		if !strings.Contains(system, tool) {
			t.Errorf("system prompt missing tool %q", tool)
		}
	}
}

func TestReportProblemTool_SeverityGuidance(t *testing.T) {
	desc := (&reportproblem.Tool{}).Schema().Description
	for _, sev := range []string{"low", "medium", "high", "critical"} {
		if !strings.Contains(desc, sev) {
			t.Errorf("report_problem description missing severity %q", sev)
		}
	}
}

func TestExecutionSystemFrame_GenericWorkDiscipline_NoCSS(t *testing.T) {
	frame := ExecutionSystemFrame()
	for _, want := range []string{
		"Work discipline",
		"NAOKI.md",
		"Deliver what was asked",
		"Build validation",
	} {
		if !strings.Contains(frame, want) {
			t.Errorf("ExecutionSystemFrame missing %q", want)
		}
	}
	for _, avoid := range []string{"Tailwind", "styling toolchain", "chromatic aberration", "CSS Modules"} {
		if strings.Contains(frame, avoid) {
			t.Errorf("ExecutionSystemFrame must not contain UI/CSS rule %q", avoid)
		}
	}
}

func TestExecutionPrompt_InvestigationTicket_ContainsTools(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "t-2",
		Name:    "Research spike",
		Purpose: ticket.PurposeInvestigation,
	}
	conv := BuildExecutionConversation(tk, "", nil)
	system := conv[0].Content
	if !strings.Contains(system, "ask_clarification") {
		t.Error("investigation ticket system prompt missing ask_clarification")
	}
}
