package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/ticket"
)

func TestExecutionPrompt_IncludesEvaluationSummary(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "Fix bug", Description: "details"}
	conv := BuildExecutionConversation(tk, "Step 1: add tests\nStep 2: ship", nil)
	if !strings.Contains(conv[0].Content, "Implementation plan (from evaluation)") {
		t.Fatal("missing evaluation section")
	}
	if !strings.Contains(conv[0].Content, "Step 1: add tests") {
		t.Fatal("missing summary text")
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

func TestExecutionPrompt_SpecialistFrameSelected(t *testing.T) {
	cases := []struct {
		agentID      string
		mustContain  string
		mustNotContain string
	}{
		{
			agentID:     agent.FrontendAgentID,
			mustContain: "Naoki Frontend",
		},
		{
			agentID:     agent.BackendAgentID,
			mustContain: "Naoki Backend",
		},
		{
			agentID:     agent.DesignerAgentID,
			mustContain: "Naoki Designer",
		},
		{
			agentID:     agent.ReactNativeAgentID,
			mustContain: "Naoki React Native",
		},
		{
			agentID:     agent.SwiftAgentID,
			mustContain: "Naoki Swift",
		},
		{
			agentID:     agent.SupabaseAgentID,
			mustContain: "Naoki Supabase",
		},
		{
			agentID:     agent.BugSolverAgentID,
			mustContain: "Naoki Bug Solver",
		},
		{
			agentID:     agent.NPMSolverAgentID,
			mustContain: "Naoki NPM Solver",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.agentID, func(t *testing.T) {
			id := tc.agentID
			tk := &ticket.Ticket{
				ID:              "t-1",
				Name:            "ticket",
				AssignedAgentID: &id,
			}
			conv := BuildExecutionConversation(tk, "", nil)
			if len(conv) == 0 {
				t.Fatal("empty conversation")
			}
			if !strings.Contains(conv[0].Content, tc.mustContain) {
				t.Errorf("agent %s: prompt missing %q", tc.agentID, tc.mustContain)
			}
		})
	}
}

func TestExecutionPrompt_NilAgentUsesDefaultFrame(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "ticket", AssignedAgentID: nil}
	conv := BuildExecutionConversation(tk, "", nil)
	// Default frame identifies as generic Naoki, not any specialist.
	for _, specialist := range []string{
		"Naoki Frontend", "Naoki Backend", "Naoki Designer",
		"Naoki React Native", "Naoki Swift", "Naoki Supabase",
		"Naoki Bug Solver", "Naoki NPM Solver",
	} {
		if strings.Contains(conv[0].Content, specialist) {
			t.Errorf("nil agent should use default frame, but found %q", specialist)
		}
	}
}

func TestExecutionPrompt_FullstackAgentUsesDefaultFrame(t *testing.T) {
	id := agent.FullstackAgentID
	tk := &ticket.Ticket{ID: "t-1", Name: "ticket", AssignedAgentID: &id}
	conv := BuildExecutionConversation(tk, "", nil)
	// Fullstack falls through to the default frame (no specialist label).
	for _, specialist := range []string{
		"Naoki Frontend", "Naoki Backend", "Naoki Designer",
	} {
		if strings.Contains(conv[0].Content, specialist) {
			t.Errorf("fullstack agent should use default frame, but found %q", specialist)
		}
	}
}

func TestExecutionPrompt_EnqueueAnyBuiltinAgent(t *testing.T) {
	// Verify every built-in agent produces a non-empty conversation.
	builtins := []string{
		agent.FullstackAgentID,
		agent.FrontendAgentID,
		agent.BackendAgentID,
		agent.DesignerAgentID,
		agent.ReactNativeAgentID,
		agent.SwiftAgentID,
		agent.SupabaseAgentID,
		agent.BugSolverAgentID,
		agent.NPMSolverAgentID,
	}
	for _, id := range builtins {
		id := id
		t.Run(id, func(t *testing.T) {
			tk := &ticket.Ticket{ID: "t-x", Name: "t", AssignedAgentID: &id}
			conv := BuildExecutionConversation(tk, "summary", nil)
			if len(conv) == 0 || conv[0].Content == "" {
				t.Errorf("agent %s produced empty conversation", id)
			}
		})
	}
}
