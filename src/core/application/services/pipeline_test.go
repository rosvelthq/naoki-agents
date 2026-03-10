package services_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/application/services"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

func cannedPipelineLLM() *mockLLMClient {
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["simple app"]}`
	synthesisJSON := `{"summary":"fix bug","root_cause_hypothesis":"off by one","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix the loop","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"run go test"}`
	verificationJSON := `{"passed":true,"issues":[],"suggestions":[]}`

	return newMockLLM(
		// Ingestion (only called for long descriptions, so this may be skipped)
		// Exploration — agent loop: one tool call + final answer
		mockLLMResponse{resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "e1", Name: "read_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 50},
		}},
		mockLLMResponse{resp: ports.LLMResponse{
			Content: explorationJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 100},
		}},
		// Synthesis — single call
		mockLLMResponse{resp: ports.LLMResponse{
			Content: synthesisJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 80},
		}},
		// Planning — single call
		mockLLMResponse{resp: ports.LLMResponse{
			Content: planJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 80},
		}},
		// Implementation — agent loop: one tool call + final
		mockLLMResponse{resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "i1", Name: "write_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 100},
		}},
		mockLLMResponse{resp: ports.LLMResponse{
			Content: "Implementation complete", FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 150},
		}},
		// Verification — agent loop: final answer
		mockLLMResponse{resp: ports.LLMResponse{
			Content: verificationJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 80},
		}},
	)
}

func TestPipeline_FullRun(t *testing.T) {
	llm := cannedPipelineLLM()
	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	pipeline := services.NewPipeline(
		llm, tools, ws, jq, logger,
		services.DefaultPhaseConfigs(),
		nil,
		3,
	)

	j := job.New("test-job-1", "issue-123", 100)
	if err := j.Start(); err != nil {
		t.Fatalf("start job: %v", err)
	}

	iss := issue.Issue{
		ExternalID:  "issue-123",
		Title:       "Fix the bug",
		Description: "Short desc",
		Assignee:    "agent-1",
	}
	issCtx := issue.IssueContext{
		Objective: iss.Title,
		Context:   iss.Description,
		RawIssue:  &iss,
	}

	result, err := pipeline.Run(context.Background(), j, issCtx)
	if err != nil {
		t.Fatalf("pipeline run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected status completed, got %s", result.Status)
	}

	if len(result.PhasesCompleted) != 6 {
		t.Errorf("expected 6 phases completed, got %d: %v", len(result.PhasesCompleted), result.PhasesCompleted)
	}

	expectedPhases := job.Phases()
	for i, p := range expectedPhases {
		if i >= len(result.PhasesCompleted) {
			break
		}
		if result.PhasesCompleted[i] != p {
			t.Errorf("phase %d: expected %s, got %s", i, p, result.PhasesCompleted[i])
		}
	}
}

func TestPipeline_VerificationRetry(t *testing.T) {
	failVerification := `{"passed":false,"issues":["test failed"],"suggestions":["fix test"]}`
	passVerification := `{"passed":true,"issues":[],"suggestions":[]}`

	// Responses for: exploration(2), synthesis(1), planning(1), implementation(2), verification-fail(1),
	// then re-planning(1), re-implementation(2), verification-pass(1)
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"test"}`

	llm := newMockLLM(
		// Exploration
		mockLLMResponse{resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning (first)
		mockLLMResponse{resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation (first)
		mockLLMResponse{resp: ports.LLMResponse{Content: "impl done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (fail)
		mockLLMResponse{resp: ports.LLMResponse{Content: failVerification, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-planning
		mockLLMResponse{resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-implementation
		mockLLMResponse{resp: ports.LLMResponse{Content: "impl v2", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (pass)
		mockLLMResponse{resp: ports.LLMResponse{Content: passVerification, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	pipeline := services.NewPipeline(llm, tools, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)

	j := job.New("retry-job", "issue-456", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-456", Title: "Bug", Description: "Short", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := pipeline.Run(context.Background(), j, issCtx)
	if err != nil {
		t.Fatalf("pipeline run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	if j.RetryCount != 1 {
		t.Errorf("expected 1 retry, got %d", j.RetryCount)
	}
}

func TestPipeline_ResumeFromCheckpoint(t *testing.T) {
	// Set up a job that already has a checkpoint at synthesis phase.
	// The pipeline should skip ingestion and exploration.
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"err","files_involved":["a.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"a.go","action":"modify"}],"files_to_modify":["a.go"],"files_to_create":[],"test_strategy":"test"}`
	verificationJSON := `{"passed":true,"issues":[],"suggestions":[]}`

	llm := newMockLLM(
		// Synthesis
		mockLLMResponse{resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation
		mockLLMResponse{resp: ports.LLMResponse{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification
		mockLLMResponse{resp: ports.LLMResponse{Content: verificationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	pipeline := services.NewPipeline(llm, tools, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)

	j := job.New("resume-job", "issue-789", 100)
	_ = j.Start()
	j.SetCheckpoint(job.Checkpoint{
		Phase:     job.PhaseSynthesis,
		Timestamp: time.Now(),
	})

	iss := issue.Issue{ExternalID: "issue-789", Title: "Feat", Description: "Short", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := pipeline.Run(context.Background(), j, issCtx)
	if err != nil {
		t.Fatalf("pipeline run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	// Should have completed only synthesis through verification (4 phases), not all 6
	if len(result.PhasesCompleted) != 4 {
		t.Errorf("expected 4 phases completed (synthesis→verification), got %d: %v",
			len(result.PhasesCompleted), result.PhasesCompleted)
	}
}
