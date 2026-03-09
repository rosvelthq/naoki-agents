package services

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// pipelineMockLLM returns canned responses for each phase in sequence.
type pipelineMockLLM struct {
	responses []ports.LLMResponse
	callIdx   int
}

func (m *pipelineMockLLM) SendMessage(_ context.Context, _ []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{}, errors.New("no more responses")
	}
	resp := m.responses[m.callIdx]
	m.callIdx++
	return resp, nil
}

type mockWorkspaceManager struct {
	createWorktreeCalled bool
	cleanupCalled        bool
}

func (m *mockWorkspaceManager) CreateWorktree(_ context.Context, _ string, _ string) (string, error) {
	m.createWorktreeCalled = true
	return "/tmp/worktree", nil
}

func (m *mockWorkspaceManager) CleanupWorktree(_ context.Context, _ string) error {
	m.cleanupCalled = true
	return nil
}

func (m *mockWorkspaceManager) CreatePR(_ context.Context, _ string, _ string, _ string) (string, error) {
	return "https://github.com/test/pr/1", nil
}

func (m *mockWorkspaceManager) CommitChanges(_ context.Context, _ string, _ string) error {
	return nil
}

func makeIngestionResponse() ports.LLMResponse {
	return ports.LLMResponse{
		Content:      "Objective: fix bug\nContext: in main.go",
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 50},
	}
}

func makeExplorationResponse() ports.LLMResponse {
	notes := dto.ExplorationNotes{
		RelevantFiles: []string{"main.go"},
		Observations:  []string{"found the bug"},
	}
	data, _ := json.Marshal(notes)
	return ports.LLMResponse{
		Content:      string(data),
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 100},
	}
}

func makeSynthesisResponse() ports.LLMResponse {
	summary := dto.ProblemSummary{
		Summary:             "bug in main.go",
		RootCauseHypothesis: "off-by-one error",
		FilesInvolved:       []string{"main.go"},
	}
	data, _ := json.Marshal(summary)
	return ports.LLMResponse{
		Content:      string(data),
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 80},
	}
}

func makePlanningResponse() ports.LLMResponse {
	plan := dto.SolutionPlan{
		Steps: []dto.PlanStep{
			{Order: 1, Description: "fix the loop", File: "main.go", Action: "modify"},
		},
		FilesToModify: []string{"main.go"},
		TestStrategy:  "run go test",
	}
	data, _ := json.Marshal(plan)
	return ports.LLMResponse{
		Content:      string(data),
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 120},
	}
}

func makeImplementationResponse() ports.LLMResponse {
	return ports.LLMResponse{
		Content:      "implementation complete",
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 200},
	}
}

func makeVerificationPassResponse() ports.LLMResponse {
	vr := dto.VerificationResult{Passed: true}
	data, _ := json.Marshal(vr)
	return ports.LLMResponse{
		Content:      string(data),
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 80},
	}
}

func makeVerificationFailResponse() ports.LLMResponse {
	vr := dto.VerificationResult{
		Passed: false,
		Issues: []string{"test failed"},
	}
	data, _ := json.Marshal(vr)
	return ports.LLMResponse{
		Content:      string(data),
		FinishReason: ports.FinishStop,
		Usage:        ports.TokenUsage{TotalTokens: 80},
	}
}

func testIssue() issue.Issue {
	return issue.Issue{
		ID:          "issue-1",
		ExternalID:  "EXT-1",
		Title:       "Fix the bug",
		Description: "There's a bug in main.go",
		Assignee:    "agent",
	}
}

func TestPipeline_HappyPath(t *testing.T) {
	llm := &pipelineMockLLM{
		responses: []ports.LLMResponse{
			makeIngestionResponse(),
			makeExplorationResponse(),
			makeSynthesisResponse(),
			makePlanningResponse(),
			makeImplementationResponse(),
			makeVerificationPassResponse(),
		},
	}

	pipeline := NewPipeline(
		llm,
		&mockToolProvider{},
		&mockWorkspaceManager{},
		&mockLogger{},
		DefaultPipelineConfig(),
		testModels,
	)

	j := job.New("job-1", "issue-1", 100)
	_ = j.Start()

	result, err := pipeline.Run(context.Background(), j, testIssue())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed status, got %s", result.Status)
	}

	if len(result.PhasesCompleted) != 6 {
		t.Errorf("expected 6 phases completed, got %d", len(result.PhasesCompleted))
	}

	if result.TokensUsed == 0 {
		t.Error("expected non-zero token usage")
	}
}

func TestPipeline_VerificationFailRetry(t *testing.T) {
	llm := &pipelineMockLLM{
		responses: []ports.LLMResponse{
			// First pass: ingestion through verification (fails)
			makeIngestionResponse(),
			makeExplorationResponse(),
			makeSynthesisResponse(),
			makePlanningResponse(),
			makeImplementationResponse(),
			makeVerificationFailResponse(),
			// Retry: planning through verification (passes)
			makePlanningResponse(),
			makeImplementationResponse(),
			makeVerificationPassResponse(),
		},
	}

	pipeline := NewPipeline(
		llm,
		&mockToolProvider{},
		&mockWorkspaceManager{},
		&mockLogger{},
		DefaultPipelineConfig(),
		testModels,
	)

	j := job.New("job-1", "issue-1", 100)
	_ = j.Start()

	result, err := pipeline.Run(context.Background(), j, testIssue())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}
}

func TestPipeline_VerificationRetryExhaustion(t *testing.T) {
	// Always fail verification
	responses := []ports.LLMResponse{
		makeIngestionResponse(),
		makeExplorationResponse(),
		makeSynthesisResponse(),
		makePlanningResponse(),
		makeImplementationResponse(),
		makeVerificationFailResponse(),
		// Retry 1
		makePlanningResponse(),
		makeImplementationResponse(),
		makeVerificationFailResponse(),
		// Retry 2
		makePlanningResponse(),
		makeImplementationResponse(),
		makeVerificationFailResponse(),
	}

	pipeline := NewPipeline(
		&pipelineMockLLM{responses: responses},
		&mockToolProvider{},
		&mockWorkspaceManager{},
		&mockLogger{},
		DefaultPipelineConfig(),
		testModels,
	)

	j := job.New("job-1", "issue-1", 100)
	_ = j.Start()

	_, err := pipeline.Run(context.Background(), j, testIssue())
	if err == nil {
		t.Fatal("expected error after retry exhaustion")
	}

	var vfErr *VerificationFailedError
	if !errors.As(err, &vfErr) {
		t.Errorf("expected VerificationFailedError, got %v", err)
	}
}

func TestPipeline_ResumeFromCheckpoint(t *testing.T) {
	// Resume from planning phase — should only run planning + implementation + verification
	llm := &pipelineMockLLM{
		responses: []ports.LLMResponse{
			makePlanningResponse(),
			makeImplementationResponse(),
			makeVerificationPassResponse(),
		},
	}

	pipeline := NewPipeline(
		llm,
		&mockToolProvider{},
		&mockWorkspaceManager{},
		&mockLogger{},
		DefaultPipelineConfig(),
		testModels,
	)

	j := job.New("job-1", "issue-1", 100)
	_ = j.Start()
	j.Phase = job.PhasePlanning

	// Set a checkpoint with existing state
	state := pipelineState{
		IssueContext: issue.IssueContext{
			Objective: "fix bug",
			Context:   "in main.go",
		},
		ExplorationNotes: dto.ExplorationNotes{
			RelevantFiles: []string{"main.go"},
		},
	}
	stateJSON, _ := json.Marshal(state)
	j.SetCheckpoint(job.Checkpoint{
		Phase:        job.PhasePlanning,
		PlanSnapshot: string(stateJSON),
	})

	result, err := pipeline.Run(context.Background(), j, testIssue())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", result.Status)
	}

	// Should have completed 3 phases (planning, implementation, verification)
	if len(result.PhasesCompleted) != 3 {
		t.Errorf("expected 3 phases completed, got %d: %v", len(result.PhasesCompleted), result.PhasesCompleted)
	}
}

func TestPipeline_TokenBudgetExceeded(t *testing.T) {
	config := DefaultPipelineConfig()
	config.TokenBudgetPerJob = 100 // Very low budget

	llm := &pipelineMockLLM{
		responses: []ports.LLMResponse{
			makeIngestionResponse(),
			{
				Content:      `{"relevant_files":["a.go"],"observations":["x"]}`,
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 200}, // Over budget
			},
		},
	}

	pipeline := NewPipeline(llm, &mockToolProvider{}, &mockWorkspaceManager{}, &mockLogger{}, config, testModels)

	j := job.New("job-1", "issue-1", 100)
	_ = j.Start()

	_, err := pipeline.Run(context.Background(), j, testIssue())
	if err == nil {
		t.Fatal("expected token budget error")
	}
}
