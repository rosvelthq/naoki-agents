package muttsu1_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/adapters/resolutionengine/muttsu1"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

func cannedPipelineLLM() *mockLLMClient {
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["simple app"]}`
	synthesisJSON := `{"summary":"fix bug","root_cause_hypothesis":"off by one","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix the loop","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"run go test"}`
	checkPassJSON := `{"passed":true,"reason":"change looks correct"}`

	return newMockLLM(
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
		llm, ws, jq, logger,
		muttsu1.DefaultPhaseConfigs(),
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
	checkFailJSON := `{"passed":false,"reason":"test failed"}`
	checkPassJSON := `{"passed":true,"reason":"looks good"}`

	// Plan: 1 modify step + test_strategy → 2 checks per verification attempt
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"test"}`

	llm := newMockLLM(
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning (first)
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation (first)
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (fail) — 2 checks: file check passes, test check fails
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkFailJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Re-implementation
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl v2", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification (pass) — 2 checks both pass
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, logger, muttsu1.DefaultPhaseConfigs(), nil, 3)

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

	engine := muttsu1.New(llm, ws, jq, logger, muttsu1.DefaultPhaseConfigs(), nil, 3)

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
		// Verification — 2 checks (file_modified + test_strategy)
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 40}}},
		mockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 40}}},
	)

	tools := newMockToolProvider(nil, nil)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, logger, muttsu1.DefaultPhaseConfigs(), nil, 3)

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

	// Verify we only consumed 4 LLM calls (impl tool+final + 2 verification checks).
	// If intermediates weren't restored, the engine would have tried to run earlier phases
	// and consumed more responses (or failed).
	if llm.CallCount() != 4 {
		t.Errorf("expected 4 LLM calls (impl loop + verification), got %d", llm.CallCount())
	}
}

func TestEngine_VerificationSkippedDoesNotRetry(t *testing.T) {
	// All verification evidence gathering fails (tool errors), so all checks are skipped.
	// The engine should complete without retrying.
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"error","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"go test"}`

	llm := newMockLLM(
		// Exploration
		mockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Synthesis
		mockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Planning
		mockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Implementation
		mockLLMResponse{Resp: ports.LLMResponse{Content: "impl done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// No verification LLM calls needed — all checks get skipped due to tool errors
	)

	// Tool provider that always returns errors (simulating infrastructure failure).
	toolErr := func(_ context.Context, name string, _ json.RawMessage) (ports.ToolResult, error) {
		return ports.ToolResult{Success: false, Error: "tool timeout: context deadline exceeded"}, nil
	}
	tools := newMockToolProvider(nil, toolErr)
	jq := newMockJobQueue()
	ws := newMockWorkspaceManager()
	logger := newMockLogger()

	engine := muttsu1.New(llm, ws, jq, logger, muttsu1.DefaultPhaseConfigs(), nil, 3)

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
