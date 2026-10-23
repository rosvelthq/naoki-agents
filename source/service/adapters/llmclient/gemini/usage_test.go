package gemini

import (
	"context"
	"net/http"
	"testing"
	"time"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
)

func TestUsageMetadataBilling(t *testing.T) {
	at := time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC)
	pricing := appvars.NewRegistry()
	if err := pricing.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "flash", Provider: "gemini", Key: "3_8_FLASH", Model: "gemini-3.8-flash", Release: "3.8",
			MaxTokenCapacity: 1_000_000, SoftCapacityLimitPercentage: 85, PublishedAt: at,
		}},
		Pricings: []appvars.LLMModelPricing{{
			ID: "price", ModelID: "flash", Tier: "OFF_PEAK", Currency: "USD",
			CPMICMScaled: 750_000, CPMICHScaled: 75_000, CPMOutScaled: 3_750_000,
			ScaleFactor: 1_000_000, EffectiveFrom: at,
		}},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: at}},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		metadata   string
		prompt     int
		completion int
		cached     int
		total      int
		cost       int64
	}{
		{"no thinking or cache", `{"promptTokenCount":120000,"candidatesTokenCount":7000,"totalTokenCount":127000}`, 120_000, 7_000, 0, 127_000, 116_250},
		{"thinking", `{"promptTokenCount":120000,"candidatesTokenCount":7000,"thoughtsTokenCount":21000,"totalTokenCount":148000}`, 120_000, 28_000, 0, 148_000, 195_000},
		{"cache", `{"promptTokenCount":120000,"candidatesTokenCount":7000,"cachedContentTokenCount":100000,"totalTokenCount":127000}`, 20_000, 7_000, 100_000, 127_000, 48_750},
		{"thinking and cache", `{"promptTokenCount":120000,"candidatesTokenCount":7000,"thoughtsTokenCount":21000,"cachedContentTokenCount":100000,"totalTokenCount":148000}`, 20_000, 28_000, 100_000, 148_000, 127_500},
		{"all input cached", `{"promptTokenCount":120000,"candidatesTokenCount":7000,"thoughtsTokenCount":21000,"cachedContentTokenCount":120000,"totalTokenCount":148000}`, 0, 28_000, 120_000, 148_000, 114_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, method := range []string{"Complete", "SendMessage"} {
				t.Run(method, func(t *testing.T) {
					client := newSendClient(t, func(*http.Request) (*http.Response, error) {
						return jsonResp(200, `{"candidates":[{"content":{"role":"model","parts":[{"text":"done"}]},"finishReason":"STOP"}],"usageMetadata":`+tc.metadata+`}`), nil
					})
					var usage output.LLMTokenUsage
					if method == "Complete" {
						res, err := client.Complete(context.Background(), nil, output.LLMCompleteOptions{Model: "gemini-3.8-flash"})
						if err != nil {
							t.Fatal(err)
						}
						usage = res.Usage
					} else {
						res, err := client.SendMessage(context.Background(), nil, nil, output.LLMSendOptions{Model: "gemini-3.8-flash"})
						if err != nil {
							t.Fatal(err)
						}
						usage = res.Usage
					}
					want := output.LLMTokenUsage{Model: "gemini-3.8-flash", PromptTokens: tc.prompt, CompletionTokens: tc.completion, CacheReadTokens: tc.cached, TotalTokens: tc.total}
					if usage != want {
						t.Fatalf("usage=%+v, want %+v", usage, want)
					}
					quote, err := pricing.QuoteLLMUsage(appvars.PriceInput{
						Model: usage.Model, At: at, PromptTokens: usage.PromptTokens,
						CompletionTokens: usage.CompletionTokens, CacheReadTokens: usage.CacheReadTokens,
					})
					if err != nil {
						t.Fatal(err)
					}
					if quote.CostScaled != tc.cost || quote.CostScaleFactor != 1_000_000 || quote.CreditsScaled != tc.cost*100 || quote.CreditsScaleFactor != 1_000_000 {
						t.Fatalf("quote=%+v, want cost=%d credits=%d at scale 1000000", quote, tc.cost, tc.cost*100)
					}
				})
			}
		})
	}
}
