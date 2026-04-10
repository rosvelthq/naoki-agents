package muttsu1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"naokiagents/adapters/resolutionengine/muttsu1"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

func highConfidenceIngestionJSON() string {
	return `{"objective":"Fix the bug","context":"Bug needs fixing","relevant_files":["main.go"],"constraints":[],"confidence_score":85,"complexity_tier":"simple","clarification_questions":[]}`
}

func cannedPipelineLLM() *mockLLMClient {
	ingestionJSON := highConfidenceIngestionJSON()
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["simple app"]}`
	synthesisJSON := `{"summary":"fix bug","root_cause_hypothesis":"off by one","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix the loop","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"run go test"}`
	checkPassJSON := `{"passed":true,"reason":"change looks correct"}`

	return newMockLLM(
		// Ingestion — confidence scoring
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: ingestionJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 30},
		}},
		// Exploration — agent loop: one tool call + final answer
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "e1", Name: "read_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 50},
		}},
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: explorationJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 100},
		}},
		// Synthesis — single call
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: synthesisJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 80},
		}},
		// Planning — single call
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: planJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 80},
		}},
		// Implementation — agent loop: one tool call + final
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "i1", Name: "write_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 100},
		}},
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: "Implementation complete", FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 150},
		}},
		// Verification — 2 isolated LLM calls (file_modified check + test_strategy check)
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: checkPassJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 40},
		}},
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: checkPassJSON, FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 40},
		}},
	)
}

func TestEngine_FullRun(t *testing.T) {
	llm := cannedPipelineLLM()
	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(
		llm, ws, jq, nil, logger,
		muttsu1.DefaultPhaseConfigs(),
		muttsu1.DefaultPipelineConfig(),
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

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected status completed, got %s", result.Status)
	}
}

func TestEngine_VerificationRetry(t *testing.T) {
	// Test strategy now uses real test execution, not LLM evaluation.
	// So we only need LLM calls for file checks, not test checks.
	checkPassJSON := `{"passed":true,"reason":"looks good"}`

	ingestionJSON := highConfidenceIngestionJSON()
	// Plan: 1 modify step + test_strategy → file check uses LLM, test check uses real execution
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"go test ./..."}`

	llm := newMockLLM(
		// Ingestion
		mockLLMResponse{Resp: ports.LLMResponse{Content: ingestionJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning (first)
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation (first)
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (fail) — file check uses LLM (passes), test check uses shell_exec (fails via mock)
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-implementation
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl v2", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (pass) — file check uses LLM, test check uses shell_exec (passes via mock)
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

	// Use sequencing tool provider: first shell_exec returns failing tests, second returns passing.
	tools := newSequencingToolProvider([]ports.ToolResult{
		{Success: false, Error: "test failed", Output: "--- FAIL: TestFoo (0.00s)\nFAIL"},
		{Success: true, Output: "--- PASS: TestFoo (0.00s)\nPASS"},
	})
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("retry-job", "issue-456", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-456", Title: "Bug", Description: "Short", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	if j.RetryCount != 1 {
		t.Errorf("expected 1 retry, got %d", j.RetryCount)
	}
}

func TestEngine_ResumeFromCheckpoint(t *testing.T) {
	// Set up a job that already has a checkpoint at synthesis phase.
	// The engine should skip ingestion and exploration.
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"err","files_involved":["a.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"a.go","action":"modify"}],"files_to_modify":["a.go"],"files_to_create":[],"test_strategy":"test"}`
	checkPassJSON := `{"passed":true,"reason":"correct"}`

	llm := newMockLLM(
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation
		mockLLMResponse{Resp: ports.LLMResponse{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification — 2 checks (file_modified + test_strategy)
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("resume-job", "issue-789", 100)
	_ = j.Start()
	j.SetCheckpoint(job.Checkpoint{
		Phase:     job.PhaseSynthesis,
		Timestamp: time.Now(),
	})

	iss := issue.Issue{ExternalID: "issue-789", Title: "Feat", Description: "Short", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}
}

func TestEngine_ResumeFromCheckpoint_RestoresIntermediates(t *testing.T) {
	// Resume at PhaseImplementation with serialized plan and intermediate state.
	// The engine should use restored data rather than running earlier phases.
	planJSON := `{"steps":[{"order":1,"description":"add handler","file":"api.go","action":"modify"}],"files_to_modify":["api.go"],"files_to_create":[],"test_strategy":"go test ./..."}`
	stateJSON := `{"exploration_notes":{"relevant_files":["api.go"],"dependencies":[],"affected_parts":["api"],"observations":["found handler"]},"problem_summary":{"summary":"missing endpoint","root_cause_hypothesis":"not implemented","files_involved":["api.go"],"constraints":[]},"impl_summary":""}`

	checkPassJSON := `{"passed":true,"reason":"correct"}`

	llm := newMockLLM(
		// Implementation (agent loop: tool call + final)
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "i1", Name: "write_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 100},
		}},
		mockLLMResponse{Resp: ports.LLMResponse{
			Content: "Implementation complete", FinishReason: ports.FinishStop,
			Usage: ports.TokenUsage{TotalTokens: 150},
		}},
		// Verification — file_modified check uses LLM, test_strategy uses real execution
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 40}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("resume-impl-job", "issue-restore", 100)
	_ = j.Start()
	j.SetCheckpoint(job.Checkpoint{
		Phase:           job.PhaseImplementation,
		PlanSnapshot:    planJSON,
		ProgressSummary: stateJSON,
		Timestamp:       time.Now(),
	})

	iss := issue.Issue{ExternalID: "issue-restore", Title: "Add endpoint", Description: "New API", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	// Verify we only consumed 3 LLM calls (impl tool+final + 1 file verification check).
	// Test strategy check now uses real shell_exec instead of LLM.
	// If intermediates weren't restored, the engine would have tried to run earlier phases
	// and consumed more responses (or failed).
	if llm.CallCount() != 3 {
		t.Errorf("expected 3 LLM calls (impl loop + file verification), got %d", llm.CallCount())
	}
}

func TestEngine_VerificationSkippedDoesNotRetry(t *testing.T) {
	// All verification evidence gathering fails (tool errors), so all checks are skipped.
	// The engine should complete without retrying.
	ingestionJSON := highConfidenceIngestionJSON()
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"go test"}`

	llm := newMockLLM(
		// Ingestion
		mockLLMResponse{Resp: ports.LLMResponse{Content: ingestionJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// No verification LLM calls - tool errors return Go errors so checks are skipped
	)

	// Tool provider that returns Go errors (simulating infrastructure failure).
	// This ensures GatherError is set and checks are properly skipped.
	toolErr := func(_ context.Context, name string, _ json.RawMessage) (ports.ToolResult, error) {
		return ports.ToolResult{}, fmt.Errorf("tool timeout: context deadline exceeded")
	}
	tools := newMockToolProvider(nil, toolErr)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("skip-job", "issue-skip", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-skip", Title: "Bug", Description: "Short", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	if j.RetryCount != 0 {
		t.Errorf("expected 0 retries (skipped checks should not trigger retry), got %d", j.RetryCount)
	}
}

// --- Done Tool Tests ---

func TestEngine_DoneToolSkipsVerification(t *testing.T) {
	// Test that when the agent calls "done" during implementation,
	// verification is skipped and the engine returns StatusCompleted.
	ingestionJSON := highConfidenceIngestionJSON()
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"go test"}`

	llm := newMockLLM(
		// Ingestion
		mockLLMResponse{Resp: ports.LLMResponse{Content: ingestionJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation - agent makes a tool call then calls "done"
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "i1", Name: "write_file", Arguments: json.RawMessage(`{}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 100},
		}},
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "d1", Name: "done", Arguments: json.RawMessage(`{"summary":"Fixed the bug by updating main.go"}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 50},
		}},
		// NO verification LLM calls should be made
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("done-job", "issue-done", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-done", Title: "Bug", Description: "Fix it", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	// Should have exactly 6 LLM calls (ingestion, exploration, synthesis, planning, 2x impl)
	// No verification calls since "done" was called
	if llm.CallCount() != 6 {
		t.Errorf("expected 6 LLM calls (no verification), got %d", llm.CallCount())
	}
}

func TestEngine_ReturnToAuthorDuringImplementation(t *testing.T) {
	// Test that when the agent calls "return_to_author" during implementation,
	// the engine returns ErrIssueReturned.
	ingestionJSON := highConfidenceIngestionJSON()
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"go test"}`

	llm := newMockLLM(
		// Ingestion
		mockLLMResponse{Resp: ports.LLMResponse{Content: ingestionJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation - agent calls "return_to_author"
		mockLLMResponse{Resp: ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls:    []ports.LLMToolCall{{ID: "r1", Name: "return_to_author", Arguments: json.RawMessage(`{"reason":"Need clarification on expected behavior"}`)}},
			Usage:        ports.TokenUsage{TotalTokens: 50},
		}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("return-job", "issue-return", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-return", Title: "Unclear", Description: "Something", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	_, err := engine.Run(context.Background(), j, issCtx, tools)
	if err == nil {
		t.Fatal("expected error for return_to_author, got nil")
	}

	// Check the return context was set
	if j.ReturnCtx == nil {
		t.Error("expected ReturnContext to be set")
	} else if j.ReturnCtx.Phase != job.PhaseImplementation {
		t.Errorf("expected phase %s, got %s", job.PhaseImplementation, j.ReturnCtx.Phase)
	}
}

// --- Confidence Gate Tests ---

func TestEngine_ConfidenceGate_LowConfidenceReturnsImmediately(t *testing.T) {
	// Ingestion returns low confidence (below 50), should return immediately.
	lowConfidenceJSON := `{"objective":"Unclear task","context":"Vague","relevant_files":[],"constraints":[],"confidence_score":30,"complexity_tier":"standard","clarification_questions":["What exactly needs to change?"]}`

	llm := newMockLLM(
		mockLLMResponse{Resp: ports.LLMResponse{Content: lowConfidenceJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("low-conf-job", "issue-low", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-low", Title: "Vague", Description: "Do something", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	_, err := engine.Run(context.Background(), j, issCtx, tools)
	if err == nil {
		t.Fatal("expected error for low confidence, got nil")
	}

	// Check the return context was set
	if j.ReturnCtx == nil {
		t.Error("expected ReturnContext to be set")
	} else if j.ReturnCtx.Phase != job.PhaseIngestion {
		t.Errorf("expected phase %s, got %s", job.PhaseIngestion, j.ReturnCtx.Phase)
	}

	// Should only have 1 LLM call (ingestion)
	if llm.CallCount() != 1 {
		t.Errorf("expected 1 LLM call (ingestion only), got %d", llm.CallCount())
	}
}

func TestEngine_ConfidenceGate_MediumConfidenceRequestsClarification(t *testing.T) {
	// Ingestion returns medium confidence (50-79), should request clarification and return.
	mediumConfidenceJSON := `{"objective":"Refactor code","context":"Some context","relevant_files":["app.go"],"constraints":[],"confidence_score":65,"complexity_tier":"standard","clarification_questions":["Which specific function should be refactored?","What is the target architecture?"]}`

	llm := newMockLLM(
		mockLLMResponse{Resp: ports.LLMResponse{Content: mediumConfidenceJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("med-conf-job", "issue-med", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-med", Title: "Refactor", Description: "Refactor the code", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	_, err := engine.Run(context.Background(), j, issCtx, tools)
	if err == nil {
		t.Fatal("expected error for medium confidence, got nil")
	}

	// Check the return context has suggestions
	if j.ReturnCtx == nil {
		t.Error("expected ReturnContext to be set")
	} else if len(j.ReturnCtx.Suggestions) != 2 {
		t.Errorf("expected 2 suggestions, got %d", len(j.ReturnCtx.Suggestions))
	}
}

func TestEngine_ConfidenceGate_HighConfidenceContinues(t *testing.T) {
	// This test verifies high confidence proceeds through the pipeline.
	// Already tested by TestEngine_FullRun, but we verify complexity is set.
	llm := cannedPipelineLLM()
	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

	j := job.New("high-conf-job", "issue-high", 100)
	_ = j.Start()

	iss := issue.Issue{ExternalID: "issue-high", Title: "Fix bug", Description: "Clear bug description", Assignee: "agent"}
	issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

	result, err := engine.Run(context.Background(), j, issCtx, tools)
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	// Verify complexity tier was set from ingestion
	if j.ComplexityTier != job.ComplexitySimple {
		t.Errorf("expected complexity tier 'simple' from ingestion, got %s", j.ComplexityTier)
	}
}

// --- Model Escalation Tests ---

func TestEscalateModelTier(t *testing.T) {
	// Test the model tier escalation matrix via exported function
	// This tests the logic indirectly through the engine behavior
	// The matrix is:
	// | Config Tier | SIMPLE | STANDARD | COMPLEX |
	// |-------------|--------|----------|---------|
	// | Light       | Light  | Medium   | Medium  |
	// | Medium      | Medium | Medium   | Heavy   |
	// | Heavy       | Heavy  | Heavy    | Heavy   |

	// We test by running the engine with different complexity tiers and checking
	// model selection through the LLM call (indirectly).
	// For now, we just verify the complexity tier is preserved on the job.

	simpleJSON := `{"objective":"Easy fix","context":"Context","relevant_files":["a.go"],"constraints":[],"confidence_score":90,"complexity_tier":"simple","clarification_questions":[]}`
	complexJSON := `{"objective":"Hard task","context":"Context","relevant_files":["a.go","b.go","c.go"],"constraints":[],"confidence_score":90,"complexity_tier":"complex","clarification_questions":[]}`

	testCases := []struct {
		name          string
		ingestionJSON string
		expectedTier  job.ComplexityTier
	}{
		{"simple complexity", simpleJSON, job.ComplexitySimple},
		{"complex complexity", complexJSON, job.ComplexityComplex},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			explorationJSON := `{"relevant_files":["a.go"],"dependencies":[],"affected_parts":["a"],"observations":["found"]}`
			synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"err","files_involved":["a.go"],"constraints":[]}`
			planJSON := `{"steps":[{"order":1,"description":"fix","file":"a.go","action":"modify"}],"files_to_modify":["a.go"],"files_to_create":[],"test_strategy":"test"}`
			checkPassJSON := `{"passed":true,"reason":"ok"}`

			llm := newMockLLM(
				mockLLMResponse{Resp: ports.LLMResponse{Content: tc.ingestionJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: "impl", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
				mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 30}}},
			)

			tools := newMockToolProvider(nil, nil)
			jq := newMockJobQueue()
			ws := newMockWorkspaceManager()
			logger := newMockLogger()

			engine := muttsu1.New(llm, ws, jq, nil, logger, muttsu1.DefaultPhaseConfigs(), muttsu1.DefaultPipelineConfig(), nil, 3)

			j := job.New("tier-job", "issue-tier", 100)
			_ = j.Start()

			iss := issue.Issue{ExternalID: "issue-tier", Title: "Task", Description: "Description", Assignee: "agent"}
			issCtx := issue.IssueContext{Objective: iss.Title, Context: iss.Description, RawIssue: &iss}

			_, err := engine.Run(context.Background(), j, issCtx, tools)
			if err != nil {
				t.Fatalf("engine run failed: %v", err)
			}

			if j.ComplexityTier != tc.expectedTier {
				t.Errorf("expected complexity tier %s, got %s", tc.expectedTier, j.ComplexityTier)
			}
		})
	}
}
