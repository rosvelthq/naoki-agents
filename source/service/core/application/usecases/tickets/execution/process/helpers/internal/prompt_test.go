package internal

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/utilities/tools/namespaces/virtual/reportproblem"
	"naokiagents/service/core/domain/ticket"
)

// TestExecutionPrompt_ContainsProactiveTools verifies that the system prompt
// includes descriptions for all three proactive communication tools. Without
// these descriptions the model cannot discover and use the tools.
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

// TestReportProblemTool_SeverityGuidance verifies severity values live on the tool schema.
func TestReportProblemTool_SeverityGuidance(t *testing.T) {
	desc := (&reportproblem.Tool{}).Schema().Description
	for _, sev := range []string{"low", "medium", "high", "critical"} {
		if !strings.Contains(desc, sev) {
			t.Errorf("report_problem description missing severity %q", sev)
		}
	}
}

// TestExecutionPrompt_InvestigationTicket_ContainsTools verifies that
// investigation tickets also carry the proactive tool descriptions.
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
