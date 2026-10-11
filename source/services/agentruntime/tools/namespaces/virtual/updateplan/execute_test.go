package updateplan

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, raw string) (string, error) {
	t.Helper()
	res, err := Run(context.Background(), nil, json.RawMessage(raw))
	return res.Content, err
}

func TestRun_HappyPath(t *testing.T) {
	content, err := run(t, `{"explanation":"laid out the screen","plan":[
		{"step":"Build VideoBackground","status":"completed"},
		{"step":"Wire fade system","status":"in_progress"},
		{"step":"Nav bar","status":"pending"}
	]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(content, "1/3 steps complete") {
		t.Errorf("expected progress 1/3 in:\n%s", content)
	}
	if !strings.Contains(content, "[x] Build VideoBackground") ||
		!strings.Contains(content, "[~] Wire fade system") ||
		!strings.Contains(content, "[ ] Nav bar") {
		t.Errorf("markers missing in:\n%s", content)
	}
}

func TestRun_RejectsEmptyPlan(t *testing.T) {
	content, err := run(t, `{"plan":[]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(content, "at least one step") {
		t.Errorf("expected empty-plan feedback, got: %s", content)
	}
}

func TestRun_RejectsInvalidStatus(t *testing.T) {
	content, err := run(t, `{"plan":[{"step":"x","status":"doing"}]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(content, "invalid status") {
		t.Errorf("expected invalid-status feedback, got: %s", content)
	}
}

func TestRun_RejectsMultipleInProgress(t *testing.T) {
	content, err := run(t, `{"plan":[
		{"step":"a","status":"in_progress"},
		{"step":"b","status":"in_progress"}
	]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(content, "one step in_progress") {
		t.Errorf("expected single-in_progress feedback, got: %s", content)
	}
}

func TestRun_RejectsEmptyStep(t *testing.T) {
	content, err := run(t, `{"plan":[{"step":"  ","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(content, "empty `step`") {
		t.Errorf("expected empty-step feedback, got: %s", content)
	}
}
