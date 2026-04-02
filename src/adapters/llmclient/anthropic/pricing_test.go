package anthropic

import (
	"math"
	"testing"

	"naokiagents/core/ports"
)

func TestComputeCost_Sonnet(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("claude-sonnet-4-20250514", usage)
	// $3.00 input + $15.00 output = $18.00
	if !almostEqual(cost, 18.00, 0.01) {
		t.Errorf("got %f, want 18.00", cost)
	}
}

func TestComputeCost_Opus(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("claude-opus-4-20250514", usage)
	// $15.00 input + $75.00 output = $90.00
	if !almostEqual(cost, 90.00, 0.01) {
		t.Errorf("got %f, want 90.00", cost)
	}
}

func TestComputeCost_Haiku(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("claude-haiku-3-5-20241022", usage)
	// $0.80 input + $4.00 output = $4.80
	if !almostEqual(cost, 4.80, 0.01) {
		t.Errorf("got %f, want 4.80", cost)
	}
}

func TestComputeCost_SmallTokenCount(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
	}
	cost := computeCost("claude-sonnet-4-20250514", usage)
	// (1000/1M * 3.00) + (500/1M * 15.00) = 0.003 + 0.0075 = 0.0105
	if !almostEqual(cost, 0.0105, 0.0001) {
		t.Errorf("got %f, want 0.0105", cost)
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
	cost := computeCost("claude-sonnet-4-20250514", ports.TokenUsage{})
	if cost != 0 {
		t.Errorf("zero tokens should cost 0, got %f", cost)
	}
}

func almostEqual(a, b, tolerance float64) bool {
	return math.Abs(a-b) < tolerance
}
