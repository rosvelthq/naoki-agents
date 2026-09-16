package appvars_test

import (
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/appvars"
)

func TestRegistryPublishesEnvPricingFXCreditsAndLimitsTogether(t *testing.T) {
	r := appvars.NewRegistry()
	effective := time.Date(2026, 2, 17, 0, 0, 0, 0, time.UTC)
	peakStart := clock(t, "06:00:00")
	peakEnd := clock(t, "10:00:00")
	data := appvars.SnapshotData{
		Entries: map[string]appvars.Entry{
			"EXTERNALS:LLMS:DEEPSEEK:BASE_URL": {Value: "https://api.deepseek.com"},
		},
		Models: []appvars.LLMModel{{
			ID: "m1", Provider: "deepseek", Key: "V4_FLASH",
			Model: "deepseek-v4-flash", Release: "202608181200",
			MaxTokenCapacity: 1_000_000, SoftCapacityLimitPercentage: 85,
			PublishedAt: effective,
		}},
		Pricings: []appvars.LLMModelPricing{
			{ID: "off", ModelID: "m1", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 220_000, CPMICHScaled: 7_000, CPMOutScaled: 660_000, ScaleFactor: 1_000_000, EffectiveFrom: effective},
			{ID: "peak", ModelID: "m1", Tier: "PEAK", Currency: "USD", CPMICMScaled: 440_000, CPMICHScaled: 14_000, CPMOutScaled: 1_320_000, ScaleFactor: 1_000_000, UTCActiveStart: peakStart, UTCActiveEnd: peakEnd, EffectiveFrom: effective},
		},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
	}
	if err := r.Replace(data); err != nil {
		t.Fatal(err)
	}

	if entry, ok := r.Lookup("EXTERNALS__LLMS__DEEPSEEK__BASE_URL"); !ok || entry.Value != "https://api.deepseek.com" {
		t.Fatalf("entry=%+v ok=%v", entry, ok)
	}
	quote, err := r.QuoteLLMUsage(appvars.PriceInput{
		Model: "deepseek/deepseek-v4-flash", At: time.Date(2026, 8, 17, 7, 0, 0, 0, time.UTC),
		PromptTokens: 1_000_000, CacheReadTokens: 1_000_000, CompletionTokens: 1_000_000,
	})
	if err != nil || quote.ModelPricingID != "peak" || quote.CostScaled != 1_774_000 || quote.CreditsScaled != 177_400_000 || quote.USDCreditID != "credit" {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
	limits, err := r.ModelLimits("deepseek/deepseek-v4-flash", quote.PricedAt)
	if err != nil || limits != 850_000 {
		t.Fatalf("limits=%+v err=%v", limits, err)
	}
	limitsRelease, err := r.ModelLimits("deepseek/deepseek-v4-flash/202608181200", quote.PricedAt)
	if err != nil || limitsRelease != 850_000 {
		t.Fatalf("release-qualified limits=%+v err=%v", limitsRelease, err)
	}
}

func TestRegistryRejectsWholeRevisionAndPreservesPreviousSnapshot(t *testing.T) {
	r := appvars.NewRegistry()
	effective := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	valid := appvars.SnapshotData{
		Entries: map[string]appvars.Entry{"A:B": {Value: "old"}},
		Models: []appvars.LLMModel{{
			ID: "m", Provider: "p", Key: "MODEL", Model: "model", Release: "1",
			MaxTokenCapacity: 100, SoftCapacityLimitPercentage: 100, PublishedAt: effective,
		}},
		Pricings:    []appvars.LLMModelPricing{{ID: "p", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
		Credits:     []appvars.USDCredit{{ID: "c", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
	}
	if err := r.Replace(valid); err != nil {
		t.Fatal(err)
	}
	invalid := valid
	invalid.Entries = map[string]appvars.Entry{"A:B": {Value: "new"}}
	invalid.Pricings = []appvars.LLMModelPricing{{ID: "bad", ModelID: "missing", Tier: "OFF_PEAK", Currency: "USD", ScaleFactor: 1}}
	if err := r.Replace(invalid); err == nil {
		t.Fatal("expected validation error")
	}
	if entry, _ := r.Lookup("A:B"); entry.Value != "old" {
		t.Fatalf("partially published entry: %+v", entry)
	}
}

func TestRegistryDropsSecretReferences(t *testing.T) {
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{Entries: map[string]appvars.Entry{"API:KEY:": {Value: "secret:cipher"}}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Lookup("API__KEY"); ok {
		t.Fatal("secret reference leaked into runtime")
	}
}

func TestRegistryRejectsCanonicalEnvKeyCollisions(t *testing.T) {
	r := appvars.NewRegistry()
	err := r.Replace(appvars.SnapshotData{Entries: map[string]appvars.Entry{
		"EXTERNALS:LLMS:DEEPSEEK:BASE-URL":    {Value: "first"},
		"EXTERNALS__LLMS__DEEPSEEK__BASE_URL": {Value: "second"},
	}})
	if err == nil {
		t.Fatal("expected canonical key collision")
	}
}

func TestQuoteHonorsStampedNonDefaultScale(t *testing.T) {
	r := appvars.NewRegistry()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := r.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "m", Provider: "p", Key: "MODEL", Model: "model", Release: "1",
			MaxTokenCapacity: 10, SoftCapacityLimitPercentage: 100, PublishedAt: at,
		}},
		Pricings:    []appvars.LLMModelPricing{{ID: "price", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 22_000_000, ScaleFactor: 100_000_000, EffectiveFrom: at}},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 100_000_000, ScaleFactor: 100_000_000, EffectiveFrom: at}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 1_000_000, ScaleFactor: 100_000_000, EffectiveFrom: at}},
	}); err != nil {
		t.Fatal(err)
	}
	quote, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "model", At: at, PromptTokens: 1_000_000})
	if err != nil || quote.CostScaled != 220_000 {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
}

func TestQuoteAccumulatesSubMicroCPMBeforeRounding(t *testing.T) {
	r := appvars.NewRegistry()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := r.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "m", Provider: "p", Key: "MODEL", Model: "model", Release: "1",
			MaxTokenCapacity: 100_000_000, SoftCapacityLimitPercentage: 100, PublishedAt: at,
		}},
		Pricings:    []appvars.LLMModelPricing{{ID: "price", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 1, ScaleFactor: 100_000_000, EffectiveFrom: at}},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 100_000_000, ScaleFactor: 100_000_000, EffectiveFrom: at}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 1, ScaleFactor: 100_000_000, EffectiveFrom: at}},
	}); err != nil {
		t.Fatal(err)
	}
	quote, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "model", At: at, PromptTokens: 100_000_000})
	if err != nil || quote.CostScaled != 1 {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
}

func TestRegistryUsesLifecycleDatesForSameModelName(t *testing.T) {
	firstPublished := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	secondPublished := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	firstRetired := secondPublished
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{
			{ID: "model-v1", Provider: "deepseek", Key: "FLASH", Model: "same-model", Release: "v1", MaxTokenCapacity: 100, SoftCapacityLimitPercentage: 80, PublishedAt: firstPublished, RetiredAt: &firstRetired},
			{ID: "model-v2", Provider: "deepseek", Key: "FLASH", Model: "same-model", Release: "v2", MaxTokenCapacity: 200, SoftCapacityLimitPercentage: 90, PublishedAt: secondPublished},
		},
		Pricings: []appvars.LLMModelPricing{
			{ID: "price-v1", ModelID: "model-v1", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: firstPublished},
			{ID: "price-v2", ModelID: "model-v2", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 2_000_000, ScaleFactor: 1_000_000, EffectiveFrom: secondPublished},
		},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: firstPublished}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: firstPublished}},
	}); err != nil {
		t.Fatal(err)
	}

	first, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "same-model", At: firstPublished.Add(time.Hour), PromptTokens: 1_000_000})
	if err != nil || first.ModelPricingID != "price-v1" {
		t.Fatalf("first quote=%+v err=%v", first, err)
	}
	second, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "same-model", At: secondPublished.Add(time.Hour), PromptTokens: 1_000_000})
	if err != nil || second.ModelPricingID != "price-v2" {
		t.Fatalf("second quote=%+v err=%v", second, err)
	}
}

func TestModelLimitsDistinguishesUnknownFromRetiredModel(t *testing.T) {
	published := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	retired := published.Add(time.Hour)
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{Models: []appvars.LLMModel{{
		ID: "model", Provider: "provider", Key: "MODEL", Model: "model", Release: "v1",
		MaxTokenCapacity: 100, SoftCapacityLimitPercentage: 80,
		PublishedAt: published, RetiredAt: &retired,
	}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ModelLimits("unknown", retired); !errors.Is(err, appvars.ErrCatalogMiss) {
		t.Fatalf("unknown error=%v", err)
	}
	if _, err := r.ModelLimits("model", retired); !errors.Is(err, appvars.ErrCatalogInactive) {
		t.Fatalf("retired error=%v", err)
	}
}

func TestRegistryModelCapabilitiesFailSoftAndActive(t *testing.T) {
	at := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{Models: []appvars.LLMModel{{
		ID: "m38", Provider: "gemini", Key: "3_8_FLASH", Model: "gemini-3.8-flash", Release: "3.8",
		MaxTokenCapacity: 1048576, SoftCapacityLimitPercentage: 85, SupportsVision: true,
		Capabilities: appvars.ModelCapabilities{
			Reasoning: &appvars.ReasoningCaps{Levels: []string{"LOW", "MEDIUM", "HIGH"}, Default: "MEDIUM"},
		},
		PublishedAt: at.Add(-time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	got := r.ModelCapabilities("gemini-3.8-flash", at)
	if got.ReasoningDefault() != "MEDIUM" {
		t.Fatalf("got %#v", got)
	}
	if miss := r.ModelCapabilities("missing-model", at); miss.Reasoning != nil || miss.Sampling != nil {
		t.Fatalf("miss should be empty, got %#v", miss)
	}
}

func TestRegistryHonorsPricingWindowSeconds(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	peakStart := clock(t, "06:00:30")
	peakEnd := clock(t, "06:01:30")
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "model", Provider: "provider", Key: "MODEL", Model: "model", Release: "v1",
			MaxTokenCapacity: 100, SoftCapacityLimitPercentage: 80, PublishedAt: at,
		}},
		Pricings: []appvars.LLMModelPricing{
			{ID: "off-peak", ModelID: "model", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at},
			{ID: "peak", ModelID: "model", Tier: "PEAK", Currency: "USD", CPMICMScaled: 2_000_000, ScaleFactor: 1_000_000, UTCActiveStart: peakStart, UTCActiveEnd: peakEnd, EffectiveFrom: at},
		},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		at      time.Time
		pricing string
	}{
		{at: time.Date(2026, 1, 1, 6, 0, 29, 0, time.UTC), pricing: "off-peak"},
		{at: time.Date(2026, 1, 1, 6, 0, 30, 0, time.UTC), pricing: "peak"},
		{at: time.Date(2026, 1, 1, 6, 1, 30, 0, time.UTC), pricing: "off-peak"},
	}
	for _, tt := range tests {
		quote, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "model", At: tt.at, PromptTokens: 1})
		if err != nil || quote.ModelPricingID != tt.pricing {
			t.Fatalf("at=%s pricing=%q err=%v", tt.at, quote.ModelPricingID, err)
		}
	}
}

func TestRegistryRejectsEquivalentOverlapsAsAmbiguous(t *testing.T) {
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	base := func() appvars.SnapshotData {
		return appvars.SnapshotData{
			Models:      []appvars.LLMModel{{ID: "model", Provider: "provider", Key: "MODEL", Model: "model", Release: "v1", MaxTokenCapacity: 100, SoftCapacityLimitPercentage: 80, PublishedAt: at.Add(-time.Hour)}},
			Pricings:    []appvars.LLMModelPricing{{ID: "price", ModelID: "model", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at.Add(-time.Hour)}},
			Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at.Add(-time.Hour)}},
			Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: at.Add(-time.Hour)}},
		}
	}
	tests := []struct {
		name   string
		mutate func(*appvars.SnapshotData)
	}{
		{name: "model versions", mutate: func(data *appvars.SnapshotData) {
			data.Models = append(data.Models, appvars.LLMModel{ID: "model-v2", Provider: "provider", Key: "MODEL", Model: "model", Release: "v2", MaxTokenCapacity: 200, SoftCapacityLimitPercentage: 80, PublishedAt: at})
		}},
		{name: "equivalent pricing", mutate: func(data *appvars.SnapshotData) {
			data.Pricings = append(data.Pricings, appvars.LLMModelPricing{ID: "price-v2", ModelID: "model", Tier: "OFF_PEAK", Currency: "USD", CPMICMScaled: 2_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at})
		}},
		{name: "currency conversion", mutate: func(data *appvars.SnapshotData) {
			data.Conversions = append(data.Conversions, appvars.USDConversion{ID: "fx-v2", Currency: "USD", ConversionRateScaled: 900_000, ScaleFactor: 1_000_000, EffectiveFrom: at})
		}},
		{name: "base credit", mutate: func(data *appvars.SnapshotData) {
			data.Credits = append(data.Credits, appvars.USDCredit{ID: "credit-v2", USDPerCreditScaled: 20_000, ScaleFactor: 1_000_000, EffectiveFrom: at})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := base()
			tt.mutate(&data)
			r := appvars.NewRegistry()
			if err := r.Replace(data); err != nil {
				t.Fatal(err)
			}
			_, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "model", At: at, PromptTokens: 1})
			if !errors.Is(err, appvars.ErrCatalogAmbiguous) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestQuoteAppliesLongContextCliffToWholeRequest(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	shortTo := 200_001
	r := appvars.NewRegistry()
	if err := r.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "m", Provider: "gemini", Key: "2_5_PRO", Model: "gemini-2.5-pro", Release: "2.5",
			MaxTokenCapacity: 1_000_000, SoftCapacityLimitPercentage: 85, PublishedAt: at,
		}},
		Pricings: []appvars.LLMModelPricing{
			{ID: "short", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD",
				CPMICMScaled: 1_250_000, CPMICHScaled: 125_000, CPMOutScaled: 10_000_000,
				ScaleFactor: 1_000_000, PromptTokensFrom: 0, PromptTokensTo: &shortTo, EffectiveFrom: at},
			{ID: "long", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD",
				CPMICMScaled: 2_500_000, CPMICHScaled: 250_000, CPMOutScaled: 15_000_000,
				ScaleFactor: 1_000_000, PromptTokensFrom: 200_001, EffectiveFrom: at},
		},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 100_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
	}); err != nil {
		t.Fatal(err)
	}

	atLimit, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "gemini-2.5-pro", At: at, PromptTokens: 200_000})
	if err != nil || atLimit.ModelPricingID != "short" {
		t.Fatalf("<=200k quote=%+v err=%v", atLimit, err)
	}
	over, err := r.QuoteLLMUsage(appvars.PriceInput{Model: "gemini-2.5-pro", At: at, PromptTokens: 300_000})
	if err != nil || over.ModelPricingID != "long" {
		t.Fatalf(">200k quote=%+v err=%v", over, err)
	}
}

func clock(t *testing.T, raw string) *time.Time {
	t.Helper()
	value, err := time.Parse("15:04:05", raw)
	if err != nil {
		t.Fatal(err)
	}
	return &value
}
