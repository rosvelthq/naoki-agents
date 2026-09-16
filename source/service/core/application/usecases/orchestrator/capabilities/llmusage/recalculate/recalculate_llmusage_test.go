package recalculate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	recalculate "naokiagents/service/core/application/usecases/orchestrator/capabilities/llmusage/recalculate"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
)

type repository struct {
	message llmusage.Message
	quote   appvars.PriceQuote
	reason  string
}

func (r *repository) GetMessageForPricing(context.Context, string) (llmusage.Message, error) {
	return r.message, nil
}

func (r *repository) AppendMessageCalculation(_ context.Context, _ string, quote appvars.PriceQuote, reason string) error {
	r.quote, r.reason = quote, reason
	return nil
}

type catalog struct {
	input appvars.PriceInput
	ok    bool
	err   error
}

func (c *catalog) QuoteLLMUsage(input appvars.PriceInput) (appvars.PriceQuote, error) {
	c.input = input
	if c.err != nil {
		return appvars.PriceQuote{}, c.err
	}
	if !c.ok {
		return appvars.PriceQuote{}, appvars.ErrCatalogMiss
	}
	return appvars.PriceQuote{
		ModelPricingID: "pricing-1",
		ConversionID:   "conversion-1",
		USDCreditID:    "credit-1",
		PricedAt:       input.At,
		CurrencyCode:   llmusage.CurrencyUSD,
	}, nil
}

func (*catalog) ModelLimits(string, time.Time) (int, error) { return 0, appvars.ErrCatalogMiss }

func (*catalog) SupportsVision(string, time.Time) bool { return false }

func (*catalog) ModelCapabilities(string, time.Time) appvars.ModelCapabilities {
	return appvars.ModelCapabilities{}
}

func TestExecuteAppendsCalculationAtBusinessTime(t *testing.T) {
	repo := &repository{message: llmusage.Message{
		Model: "deepseek/v4", PromptTokens: 10, CompletionTokens: 4,
		CacheReadTokens: 3, CacheCreationTokens: 2,
	}}
	prices := &catalog{ok: true}
	uc := recalculate.NewUseCase(repo, prices)
	at := time.Date(2026, 8, 17, 13, 0, 0, 0, time.UTC)

	_, err := uc.Execute(context.Background(), recalculate.Command{
		MessageID: "00000000-0000-0000-0000-000000000001", PricedAt: at, Reason: llmusage.CalculationReasonCorrection,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !prices.input.At.Equal(at) || !repo.quote.PricedAt.Equal(at) || repo.reason != llmusage.CalculationReasonCorrection {
		t.Fatalf("input=%+v quote=%+v reason=%q", prices.input, repo.quote, repo.reason)
	}
}

func TestExecuteRejectsInvalidReason(t *testing.T) {
	uc := recalculate.NewUseCase(&repository{}, &catalog{ok: true})
	_, err := uc.Execute(context.Background(), recalculate.Command{
		MessageID: "00000000-0000-0000-0000-000000000001", PricedAt: time.Now(), Reason: "retry",
	})
	if !errors.Is(err, recalculate.ErrInvalidCommand) {
		t.Fatalf("error=%v", err)
	}
}

func TestExecuteReportsAmbiguousCatalog(t *testing.T) {
	uc := recalculate.NewUseCase(
		&repository{message: llmusage.Message{Model: "same-model"}},
		&catalog{err: appvars.ErrCatalogAmbiguous},
	)
	_, err := uc.Execute(context.Background(), recalculate.Command{
		MessageID: "00000000-0000-0000-0000-000000000001", PricedAt: time.Now(), Reason: llmusage.CalculationReasonManual,
	})
	if !errors.Is(err, recalculate.ErrCatalogAmbiguous) {
		t.Fatalf("error=%v", err)
	}
}
