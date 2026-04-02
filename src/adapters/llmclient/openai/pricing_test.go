package openai

import (
	"math"
	"testing"

	"naokiagents/core/ports"
)

func TestComputeCost_GPT4o(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("gpt-4o", usage)
	// $2.50 input + $10.00 output = $12.50
	if !almostEqual(cost, 12.50, 0.01) {
		t.Errorf("got %f, want 12.50", cost)
	}
}

func TestComputeCost_GPT4oMini(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("gpt-4o-mini", usage)
	// $0.15 input + $0.60 output = $0.75
	if !almostEqual(cost, 0.75, 0.01) {
		t.Errorf("got %f, want 0.75", cost)
	}
}

func TestComputeCost_SmallTokenCount(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
	}
	cost := computeCost("gpt-4o", usage)
	// (1000/1M * 2.50) + (500/1M * 10.00) = 0.0025 + 0.005 = 0.0075
	if !almostEqual(cost, 0.0075, 0.0001) {
		t.Errorf("got %f, want 0.0075", cost)
	}
}

func TestComputeCost_UnknownModel(t *testing.T) {
	usage := ports.TokenUsage{PromptTokens: 1000, CompletionTokens: 1000}
	cost := computeCost("unknown-model", usage)
	if cost != 0 {
		t.Errorf("unknown model should return 0, got %f", cost)
	}
}

func TestComputeCost_ZeroTokens(t *testing.T) {
	cost := computeCost("gpt-4o", ports.TokenUsage{})
	if cost != 0 {
		t.Errorf("zero tokens should cost 0, got %f", cost)
	}
}

func almostEqual(a, b, tolerance float64) bool {
	return math.Abs(a-b) < tolerance
}
