package process

import (
	"testing"

	"naokiagents/service/core/domain/codereview"
)

func TestComputeScore_CleanOutput(t *testing.T) {
	score := computeScore(ReviewOutput{
		Summary:    "looks good",
		HasTests:   true,
		LinesAdded: 10,
	})
	if score != 100 {
		t.Fatalf("score = %d, want 100", score)
	}
}

func TestComputeScore_CriticalFindings(t *testing.T) {
	score := computeScore(ReviewOutput{
		Summary: "issues found",
		Findings: []codereview.Finding{
			{Kind: codereview.FindingCritical},
			{Kind: codereview.FindingCritical},
		},
	})
	if score != 65 {
		t.Fatalf("score = %d, want 65", score)
	}
}

func TestComputeScore_NoTestsBehaviouralChange(t *testing.T) {
	score := computeScore(ReviewOutput{
		Summary:    "large diff",
		LinesAdded: 50,
		HasTests:   false,
	})
	if score != 95 {
		t.Fatalf("score = %d, want 95", score)
	}
}

func TestComputeScore_ClampedAtZero(t *testing.T) {
	var findings []codereview.Finding
	for i := 0; i < 10; i++ {
		findings = append(findings, codereview.Finding{Kind: codereview.FindingCritical})
	}
	score := computeScore(ReviewOutput{Summary: "many criticals", Findings: findings})
	if score != 0 {
		t.Fatalf("score = %d, want 0", score)
	}
}

func TestDeriveVerdict(t *testing.T) {
	if v := deriveVerdict(70, 70); v != codereview.VerdictApprove {
		t.Fatalf("at threshold: %v", v)
	}
	if v := deriveVerdict(69, 70); v != codereview.VerdictReject {
		t.Fatalf("below threshold: %v", v)
	}
}

func TestConfigThresholdDefault(t *testing.T) {
	if got := (Config{}).threshold(); got != 70 {
		t.Fatalf("default threshold = %d, want 70", got)
	}
	if got := (Config{Threshold: 80}).threshold(); got != 80 {
		t.Fatalf("custom threshold = %d, want 80", got)
	}
}

func TestSplitFullName(t *testing.T) {
	owner, name, err := splitFullName("acme/widget")
	if err != nil || owner != "acme" || name != "widget" {
		t.Fatalf("got %q/%q err=%v", owner, name, err)
	}
	if _, _, err := splitFullName("bad"); err == nil {
		t.Fatal("expected error for missing slash")
	}
}
