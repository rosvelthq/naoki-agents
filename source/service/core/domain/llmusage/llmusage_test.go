package llmusage_test

import (
	"math"
	"testing"

	"naokiagents/service/core/domain/llmusage"
)

func TestSanitizeMessageError(t *testing.T) {
	if got := llmusage.SanitizeMessageError(""); got != "" {
		t.Fatalf("empty = %q", got)
	}
	if got := llmusage.SanitizeMessageError("provider leaked sk-abc"); got != llmusage.MessageErrorFailed {
		t.Fatalf("sanitized = %q", got)
	}
}

func TestNormalizeAttribution(t *testing.T) {
	got := llmusage.NormalizeAttribution(llmusage.Attribution{})
	if got.TurnKind != llmusage.TurnKindUnattributed || got.PlateKind != llmusage.PlateUnknown {
		t.Fatalf("got %+v", got)
	}
	if got.CurrencyCode != llmusage.CurrencyUSD {
		t.Fatalf("currency = %q", got.CurrencyCode)
	}
}

func TestMajorToScaled_RoundTripDisplay(t *testing.T) {
	cases := []struct {
		major  float64
		scaled int64
	}{
		{0, 0},
		{0.02, 20_000},
		{1.25, 1_250_000},
		{0.000001, 1},
		{-1, 0},
		{math.NaN(), 0},
		{math.Inf(1), 0},
	}
	for _, tc := range cases {
		got := llmusage.MajorToScaled(tc.major)
		if got != tc.scaled {
			t.Fatalf("MajorToScaled(%v) = %d, want %d", tc.major, got, tc.scaled)
		}
	}
	if got := llmusage.ScaledToMajor(20_000); got != 0.02 {
		t.Fatalf("ScaledToMajor = %v", got)
	}
	var sum int64
	for i := 0; i < 1000; i++ {
		sum += llmusage.MajorToScaled(0.01)
	}
	if sum != 1_000*10_000 {
		t.Fatalf("sum scaled = %d", sum)
	}
}

func TestNormalizeCurrencyCode(t *testing.T) {
	if got := llmusage.NormalizeCurrencyCode(" eur "); got != "EUR" {
		t.Fatalf("got %q", got)
	}
	if got := llmusage.NormalizeCurrencyCode(""); got != llmusage.CurrencyUSD {
		t.Fatalf("default = %q", got)
	}
}
