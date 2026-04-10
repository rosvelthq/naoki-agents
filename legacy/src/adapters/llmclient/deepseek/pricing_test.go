package deepseek

import (
	"math"
	"testing"

	"naokiagents/core/ports"
)

func TestComputeCost_DeepSeekChat(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("deepseek-chat", usage)
	// $0.14 input + $0.28 output = $0.42
	if !almostEqual(cost, 0.42, 0.001) {
		t.Errorf("got %f, want 0.42", cost)
	}
}

func TestComputeCost_DeepSeekReasoner(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1_000_000,
		CompletionTokens: 1_000_000,
	}
	cost := computeCost("deepseek-reasoner", usage)
	// $0.55 input + $2.19 output = $2.74
	if !almostEqual(cost, 2.74, 0.001) {
		t.Errorf("got %f, want 2.74", cost)
	}
}

func TestComputeCost_SmallTokenCount(t *testing.T) {
	usage := ports.TokenUsage{
		PromptTokens:     1000,
		CompletionTokens: 500,
	}
	cost := computeCost("deepseek-chat", usage)
	// (1000/1M * 0.14) + (500/1M * 0.28) = 0.00014 + 0.00014 = 0.00028
	if !almostEqual(cost, 0.00028, 0.00001) {
		t.Errorf("got %f, want 0.00028", cost)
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
	cost := computeCost("deepseek-chat", ports.TokenUsage{})
	if cost != 0 {
		t.Errorf("zero tokens should cost 0, got %f", cost)
	}
}

func almostEqual(a, b, tolerance float64) bool {
	return math.Abs(a-b) < tolerance
}
