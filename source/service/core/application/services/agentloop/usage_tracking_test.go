package agentloop_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

var _ output.LLMUsageRepository = (*fakeUsageRepo)(nil)

type fakeUsageRepo struct {
	turns          []llmusage.Turn
	msgs           []llmusage.Message
	live           []llmusage.Message
	totals         llmusage.PlateTotals
	finalizeN      atomic.Int32
	failTimes      int32
	startedIDs     int
	finalizeCtxErr error
}

func (f *fakeUsageRepo) StartTurn(_ context.Context, attr llmusage.Attribution) (llmusage.Turn, error) {
	attr = llmusage.NormalizeAttribution(attr)
	f.startedIDs++
	turn := llmusage.Turn{
		ID:             "turn-1",
		OrganizationID: attr.OrganizationID,
		TurnKind:       attr.TurnKind,
		PlateKind:      attr.PlateKind,
		PlateID:        attr.PlateID,
		Model:          attr.Model,
		CurrencyCode:   attr.CurrencyCode,
	}
	f.turns = append(f.turns, turn)
	return turn, nil
}

func (f *fakeUsageRepo) RecordMessage(_ context.Context, msg llmusage.Message) error {
	f.live = append(f.live, msg)
	return nil
}

func (f *fakeUsageRepo) ListOpenTurns(context.Context, time.Time, int) ([]llmusage.Turn, error) {
	return nil, nil
}

func (f *fakeUsageRepo) RecoverOpenTurns(context.Context, time.Time, int) (int, error) {
	return 0, nil
}

func (f *fakeUsageRepo) FinalizeTurn(ctx context.Context, in output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	f.finalizeCtxErr = ctx.Err()
	n := f.finalizeN.Add(1)
	if n <= f.failTimes {
		return llmusage.Turn{}, llmusage.PlateTotals{}, errors.New("transient db blip")
	}
	turnID := in.TurnID
	if turnID == "" {
		turnID = "turn-late"
	}
	f.msgs = append(f.msgs, in.Messages...)
	patch := in.Patch
	patch.ID = turnID
	f.turns = append(f.turns, patch)
	f.totals.TurnCount++
	f.totals.TotalTokens += patch.TotalTokens
	f.totals.CostScaled += patch.CostScaled
	f.totals.CreditsScaled += patch.CreditsScaled
	f.totals.PromptTokens += patch.PromptTokens
	f.totals.CompletionTokens += patch.CompletionTokens
	f.totals.CurrencyCode = llmusage.NormalizeCurrencyCode(in.Attr.CurrencyCode)
	return patch, f.totals, nil
}

type fakePricingCatalog struct {
	quote appvars.PriceQuote
	err   error
}

func priced(cost int64) fakePricingCatalog {
	return fakePricingCatalog{quote: appvars.PriceQuote{
		ModelPricingID: "price", ConversionID: "fx", USDCreditID: "credit",
		CostScaled: cost, CreditsScaled: cost * 10,
		CostScaleFactor: 1_000_000, CreditsScaleFactor: 1_000_000,
		CurrencyCode: "USD", PricedAt: time.Now().UTC(),
	}}
}

func (f fakePricingCatalog) QuoteLLMUsage(appvars.PriceInput) (appvars.PriceQuote, error) {
	return f.quote, f.err
}

func (fakePricingCatalog) ModelLimits(string, time.Time) (int, error) {
	return 0, appvars.ErrCatalogMiss
}

func (fakePricingCatalog) SupportsVision(string, time.Time) bool { return false }

func (fakePricingCatalog) ModelCapabilities(string, time.Time) appvars.ModelCapabilities {
	return appvars.ModelCapabilities{}
}

func (f *fakeUsageRepo) SumPlate(_ context.Context, organizationID, plateKind, plateID, currencyCode string) (llmusage.PlateTotals, error) {
	f.totals.OrganizationID = organizationID
	f.totals.PlateKind = plateKind
	f.totals.PlateID = plateID
	f.totals.CurrencyCode = llmusage.NormalizeCurrencyCode(currencyCode)
	return f.totals, nil
}

func (f *fakeUsageRepo) SumOrganization(_ context.Context, organizationID, currencyCode string, _, _ time.Time) (llmusage.PeriodTotals, error) {
	return llmusage.PeriodTotals{
		OrganizationID: organizationID,
		CurrencyCode:   llmusage.NormalizeCurrencyCode(currencyCode),
		TurnCount:      int64(f.totals.TurnCount),
		TotalTokens:    int64(f.totals.TotalTokens),
		CostScaled:     f.totals.CostScaled,
	}, nil
}

type stubLoop struct {
	result  agentloop.RunResult
	err     error
	onTurn  *agentloop.TurnEvent
	onTurns []agentloop.TurnEvent
}

func (s stubLoop) Run(ctx context.Context, in agentloop.RunInput) (agentloop.RunResult, error) {
	if in.Events != nil && in.Events.OnTurn != nil {
		switch {
		case len(s.onTurns) > 0:
			for _, ev := range s.onTurns {
				in.Events.OnTurn(ctx, ev)
			}
		default:
			ev := agentloop.TurnEvent{
				Iteration: 1,
				Response: &output.LLMSendResponse{
					Content: "hi",
					Usage: output.LLMTokenUsage{
						PromptTokens:     10,
						CompletionTokens: 5,
						TotalTokens:      15,
					},
				},
			}
			if s.onTurn != nil {
				ev = *s.onTurn
			}
			in.Events.OnTurn(ctx, ev)
		}
	}
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, s.result)
	}
	return s.result, s.err
}

func TestTrackUsage_BuffersThenFinalizesOnce(t *testing.T) {
	repo := &fakeUsageRepo{totals: llmusage.PlateTotals{TotalTokens: 25, CostScaled: 30_000, CreditsScaled: 300_000, CurrencyCode: llmusage.CurrencyUSD}}
	inner := stubLoop{result: agentloop.RunResult{
		StopReason:     agentloop.StopDone,
		IterationCount: 1,
		TokensUsed:     15,
		CostUSD:        0.02,
		FinalMessage:   "hi",
	}}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)

	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Options: agentloop.RunOptions{Model: "deepseek/deepseek-chat"},
		Usage: llmusage.Attribution{
			OrganizationID: "org-1",
			TurnKind:       llmusage.TurnKindChat,
			PlateKind:      llmusage.PlateThread,
			PlateID:        "thread-1",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UsageTurnID != "turn-1" {
		t.Fatalf("UsageTurnID = %q", got.UsageTurnID)
	}
	if got.CreditsScaled != 200_000 || got.CreditsScaleFactor != 1_000_000 {
		t.Fatalf("turn credits = scaled=%d factor=%d", got.CreditsScaled, got.CreditsScaleFactor)
	}
	if got.PlateTokensUsed != 40 || got.PlateCreditsScaled != 500_000 {
		t.Fatalf("plate totals = tokens=%d credits=%d",
			got.PlateTokensUsed, got.PlateCreditsScaled)
	}
	if repo.finalizeN.Load() != 1 {
		t.Fatalf("finalize calls = %d", repo.finalizeN.Load())
	}
	if len(repo.msgs) != 1 || repo.msgs[0].TotalTokens != 15 || repo.msgs[0].CostScaled != 20_000 {
		t.Fatalf("messages = %+v", repo.msgs)
	}
	if repo.msgs[0].CurrencyCode != llmusage.CurrencyUSD {
		t.Fatalf("msg currency = %q", repo.msgs[0].CurrencyCode)
	}
	if len(repo.live) != 1 || repo.live[0].TurnID != "turn-1" || repo.live[0].CostScaled != 20_000 {
		t.Fatalf("live persist = %+v", repo.live)
	}
}

func TestTrackUsage_CanonicalizesMixedOddScaleFactors(t *testing.T) {
	repo := &fakeUsageRepo{totals: llmusage.PlateTotals{TotalTokens: 0, CurrencyCode: llmusage.CurrencyUSD}}
	quotes := []appvars.PriceQuote{
		{ModelPricingID: "p1", ConversionID: "fx", USDCreditID: "c", CostScaled: 2, CostScaleFactor: 3, CreditsScaled: 2, CreditsScaleFactor: 3, CurrencyCode: "USD", PricedAt: time.Now().UTC()},
		{ModelPricingID: "p2", ConversionID: "fx", USDCreditID: "c", CostScaled: 4, CostScaleFactor: 7, CreditsScaled: 4, CreditsScaleFactor: 7, CurrencyCode: "USD", PricedAt: time.Now().UTC()},
		{ModelPricingID: "p3", ConversionID: "fx", USDCreditID: "c", CostScaled: 5, CostScaleFactor: 11, CreditsScaled: 5, CreditsScaleFactor: 11, CurrencyCode: "USD", PricedAt: time.Now().UTC()},
	}
	var n atomic.Int32
	pricing := seqPricingCatalog{quotes: quotes, n: &n}
	inner := stubLoop{
		result: agentloop.RunResult{StopReason: agentloop.StopDone, IterationCount: 3, TokensUsed: 9},
		onTurns: []agentloop.TurnEvent{
			{Iteration: 1, Response: &output.LLMSendResponse{Usage: output.LLMTokenUsage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}}},
			{Iteration: 2, Response: &output.LLMSendResponse{Usage: output.LLMTokenUsage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}}},
			{Iteration: 3, Response: &output.LLMSendResponse{Usage: output.LLMTokenUsage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}}},
		},
	}
	loop := agentloop.TrackUsage(inner, repo, pricing, output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Options: agentloop.RunOptions{Model: "deepseek/deepseek-chat"},
		Usage:   llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread, PlateID: "t1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCost := llmusage.SumCanonicalCosts(
		llmusage.Money{Scaled: 2, Factor: 3},
		llmusage.Money{Scaled: 4, Factor: 7},
		llmusage.Money{Scaled: 5, Factor: 11},
	)
	wantCredits := llmusage.SumCanonicalCredits(
		llmusage.Money{Scaled: 2, Factor: 3},
		llmusage.Money{Scaled: 4, Factor: 7},
		llmusage.Money{Scaled: 5, Factor: 11},
	)
	if got.CostScaled != wantCost.Scaled || got.CreditsScaled != wantCredits.Scaled {
		t.Fatalf("got cost=%d credits=%d want cost=%d credits=%d", got.CostScaled, got.CreditsScaled, wantCost.Scaled, wantCredits.Scaled)
	}
	if got.CreditsScaleFactor != llmusage.DefaultCreditsScaleFactor {
		t.Fatalf("credits factor=%d", got.CreditsScaleFactor)
	}
	naive := int64(2 + 4 + 5)
	if got.CostScaled == naive {
		t.Fatalf("canonical sum must not equal naive %d", naive)
	}
	if len(repo.msgs) != 3 {
		t.Fatalf("msgs=%d", len(repo.msgs))
	}
	// Message rows keep catalog-native factors.
	if repo.msgs[0].CostScaleFactor != 3 || repo.msgs[1].CostScaleFactor != 7 || repo.msgs[2].CostScaleFactor != 11 {
		t.Fatalf("native factors lost: %+v", repo.msgs)
	}
	patch := repo.turns[len(repo.turns)-1]
	if patch.CostScaled != wantCost.Scaled || patch.CostScaleFactor != llmusage.DefaultScaleFactor {
		t.Fatalf("turn patch=%+v", patch)
	}
}

type seqPricingCatalog struct {
	quotes []appvars.PriceQuote
	n      *atomic.Int32
}

func (s seqPricingCatalog) QuoteLLMUsage(appvars.PriceInput) (appvars.PriceQuote, error) {
	i := int(s.n.Add(1) - 1)
	if i >= len(s.quotes) {
		return appvars.PriceQuote{}, appvars.ErrCatalogMiss
	}
	return s.quotes[i], nil
}

func (seqPricingCatalog) ModelLimits(string, time.Time) (int, error) {
	return 0, appvars.ErrCatalogMiss
}

func (seqPricingCatalog) SupportsVision(string, time.Time) bool { return false }

func (seqPricingCatalog) ModelCapabilities(string, time.Time) appvars.ModelCapabilities {
	return appvars.ModelCapabilities{}
}

func TestTrackUsage_PersistsCatalogQuoteProvenance(t *testing.T) {
	repo := &fakeUsageRepo{}
	pricedAt := time.Date(2026, 8, 17, 7, 0, 0, 0, time.UTC)
	pricing := fakePricingCatalog{quote: appvars.PriceQuote{
		ModelPricingID: "price-1", ConversionID: "fx-1", USDCreditID: "credit-1",
		CostScaled: 225, CurrencyCode: "USD", PricedAt: pricedAt,
	}}
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopDone, IterationCount: 1, TokensUsed: 15, CostUSD: 99}}
	loop := agentloop.TrackUsage(inner, repo, pricing, output.Discard)

	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Options: agentloop.RunOptions{Model: "deepseek/deepseek-v4-pro"},
		Usage:   llmusage.Attribution{TurnKind: llmusage.TurnKindChat},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.CostScaled != 225 || got.CostUSD != 0.000225 || len(repo.msgs) != 1 {
		t.Fatalf("result=%+v messages=%+v", got, repo.msgs)
	}
	msg := repo.msgs[0]
	if msg.ModelPricingID != "price-1" || msg.ConversionID != "fx-1" || msg.USDCreditID != "credit-1" ||
		msg.PricedAt == nil || !msg.PricedAt.Equal(pricedAt) {
		t.Fatalf("provenance = %+v", msg)
	}
	if msg.PricingStatus != llmusage.PricingStatusPriced || msg.PricingError != "" {
		t.Fatalf("pricing state = %+v", msg)
	}
}

func TestTrackUsage_RetriesFinalize(t *testing.T) {
	repo := &fakeUsageRepo{failTimes: 2}
	inner := stubLoop{result: agentloop.RunResult{
		StopReason:     agentloop.StopDone,
		IterationCount: 1,
		TokensUsed:     15,
		CostUSD:        0.02,
	}}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UsageTurnID == "" {
		t.Fatal("expected finalize success after retries")
	}
	if repo.finalizeN.Load() != 3 {
		t.Fatalf("finalize calls = %d, want 3", repo.finalizeN.Load())
	}
}

func TestTrackUsage_SanitizesMessageErrors(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{
		result: agentloop.RunResult{StopReason: agentloop.StopProviderError, IterationCount: 1},
		onTurn: &agentloop.TurnEvent{
			Iteration: 1,
			Err:       errors.New("secret api key sk-live-xxx leaked in provider body"),
		},
	}
	loop := agentloop.TrackUsage(inner, repo, nil, output.Discard)
	_, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.msgs) != 1 {
		t.Fatalf("msgs=%d", len(repo.msgs))
	}
	if repo.msgs[0].Error != llmusage.MessageErrorFailed {
		t.Fatalf("error marker = %q", repo.msgs[0].Error)
	}
}

func TestTrackUsage_NilRepoPassthrough(t *testing.T) {
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopDone}}
	loop := agentloop.TrackUsage(inner, nil, nil, nil)
	got, err := loop.Run(context.Background(), agentloop.RunInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got.StopReason != agentloop.StopDone {
		t.Fatalf("stop = %s", got.StopReason)
	}
}

func TestTrackUsage_LateFinalizeWhenStartFails(t *testing.T) {
	repo := &startFailRepo{fakeUsageRepo: fakeUsageRepo{}}
	inner := stubLoop{result: agentloop.RunResult{
		StopReason: agentloop.StopDone, IterationCount: 1, TokensUsed: 3, CostUSD: 0.01,
	}}
	loop := agentloop.TrackUsage(inner, repo, nil, output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread, PlateID: "t1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UsageTurnID != "turn-late" {
		t.Fatalf("UsageTurnID = %q", got.UsageTurnID)
	}
	if len(repo.live) != 0 {
		t.Fatalf("record without turn id: %+v", repo.live)
	}
}

type startFailRepo struct {
	fakeUsageRepo
}

func (s *startFailRepo) StartTurn(context.Context, llmusage.Attribution) (llmusage.Turn, error) {
	return llmusage.Turn{}, errors.New("db down")
}

func TestTrackUsage_UsesEngineModelWhenAttributionEmpty(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{result: agentloop.RunResult{
		StopReason:     agentloop.StopDone,
		IterationCount: 1,
		TokensUsed:     15,
		CostUSD:        0.02,
		Model:          "deepseek/deepseek-chat",
	}}
	loop := agentloop.TrackUsage(inner, repo, nil, output.Discard)
	_, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindTicketExecution},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.msgs) != 1 || repo.msgs[0].Model != "deepseek/deepseek-chat" {
		t.Fatalf("messages = %+v", repo.msgs)
	}
	if len(repo.turns) < 2 || repo.turns[len(repo.turns)-1].Model != "deepseek/deepseek-chat" {
		t.Fatalf("turns = %+v", repo.turns)
	}
}

func TestTrackUsage_CancelledRequestStillFinalizes(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopCancelled, TokensUsed: 15, CostUSD: 0.02}}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := loop.Run(ctx, agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread, PlateID: "t1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.UsageTurnID == "" {
		t.Fatal("expected finalize after client cancel")
	}
	if repo.finalizeCtxErr != nil {
		t.Fatalf("finalize ran under cancelled ctx: %v", repo.finalizeCtxErr)
	}
	if len(repo.msgs) != 1 || repo.msgs[0].CostScaled != 20_000 {
		t.Fatalf("spend dropped on cancel: %+v", repo.msgs)
	}
}

func TestTrackUsage_InnerErrorStillBills(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{
		result: agentloop.RunResult{StopReason: agentloop.StopProviderError, TokensUsed: 15, CostUSD: 0.02},
		err:    errors.New("provider down"),
	}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)
	_, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat},
	})
	if err == nil {
		t.Fatal("expected inner error")
	}
	if repo.finalizeN.Load() != 1 || len(repo.msgs) != 1 || repo.turns[len(repo.turns)-1].CostScaled != 20_000 {
		t.Fatalf("unbilled error path: msgs=%+v turns=%+v", repo.msgs, repo.turns)
	}
}

func TestTrackUsage_SumsIterationsAndIgnoresResultFloatDrift(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{
		result: agentloop.RunResult{StopReason: agentloop.StopDone, IterationCount: 2, TokensUsed: 30, CostUSD: 0.99},
		onTurns: []agentloop.TurnEvent{
			{Iteration: 1, Response: &output.LLMSendResponse{Usage: output.LLMTokenUsage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}}},
			{Iteration: 2, Response: &output.LLMSendResponse{Usage: output.LLMTokenUsage{PromptTokens: 8, CompletionTokens: 7, TotalTokens: 15}}},
		},
	}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)
	_, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat},
	})
	if err != nil {
		t.Fatal(err)
	}
	patch := repo.turns[len(repo.turns)-1]
	if patch.CostScaled != 40_000 || patch.PromptTokens != 18 || patch.CompletionTokens != 12 {
		t.Fatalf("patch = %+v", patch)
	}
	if len(repo.msgs) != 2 {
		t.Fatalf("msgs=%d", len(repo.msgs))
	}
}

func TestTrackUsage_CatalogMissIsExplicitlyUnpriced(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopDone, TokensUsed: 15, CostUSD: 99}}
	loop := agentloop.TrackUsage(inner, repo, nil, output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{Usage: llmusage.Attribution{TurnKind: llmusage.TurnKindChat}})
	if err != nil {
		t.Fatal(err)
	}
	if got.CostScaled != 0 || len(repo.msgs) != 1 {
		t.Fatalf("provider fallback billed: result=%+v messages=%+v", got, repo.msgs)
	}
	msg := repo.msgs[0]
	if msg.PricingStatus != llmusage.PricingStatusUnpriced || msg.PricingError != llmusage.PricingErrorCatalogMiss {
		t.Fatalf("missing reconciliation state: %+v", msg)
	}
}

func TestTrackUsage_CatalogAmbiguityIsExplicitlyUnpriced(t *testing.T) {
	repo := &fakeUsageRepo{}
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopDone, TokensUsed: 15}}
	loop := agentloop.TrackUsage(inner, repo, fakePricingCatalog{err: appvars.ErrCatalogAmbiguous}, output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{Usage: llmusage.Attribution{TurnKind: llmusage.TurnKindChat}})
	if err != nil {
		t.Fatal(err)
	}
	if got.CostScaled != 0 || len(repo.msgs) != 1 {
		t.Fatalf("ambiguous catalog billed usage: result=%+v messages=%+v", got, repo.msgs)
	}
	if repo.msgs[0].PricingError != llmusage.PricingErrorAmbiguous {
		t.Fatalf("pricing error=%q", repo.msgs[0].PricingError)
	}
}

func TestTrackUsage_FinalizeFailureDoesNotFailLoop(t *testing.T) {
	repo := &fakeUsageRepo{failTimes: 99}
	inner := stubLoop{result: agentloop.RunResult{StopReason: agentloop.StopDone, TokensUsed: 15, CostUSD: 0.02}}
	loop := agentloop.TrackUsage(inner, repo, priced(20_000), output.Discard)
	got, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.StopReason != agentloop.StopDone {
		t.Fatalf("stop = %s", got.StopReason)
	}
	if got.UsageTurnID != "" {
		t.Fatalf("expected empty UsageTurnID after finalize exhaustion, got %q", got.UsageTurnID)
	}
	if len(repo.live) != 1 || repo.live[0].CostScaled != 20_000 {
		t.Fatalf("crash-durable live row missing after finalize fail: %+v", repo.live)
	}
}

// TrackUsage forwards RunEvents by copying the struct, not by listing the
// fields it knows about. The difference is invisible until someone adds a
// callback: an enumerating decorator keeps compiling and quietly drops it.
// OnLLMExchange is the one that already happened; this pins it, and pins the
// property the composition root relies on to nest the two decorators either
// way round.
func TestTrackUsageForwardsEveryEvent(t *testing.T) {
	t.Parallel()

	calls := map[string]int{}
	events := &agentloop.RunEvents{
		OnConversationAppend: func(context.Context, output.LLMMessage) error {
			calls["append"]++
			return nil
		},
		OnContentDelta:      func(context.Context, string) { calls["delta"]++ },
		OnToolCallAnnounced: func(context.Context, string, string) { calls["announced"]++ },
		OnToolCall:          func(context.Context, agentloop.ToolCallEvent) { calls["call"]++ },
		OnToolResult:        func(context.Context, agentloop.ToolResultEvent) { calls["result"]++ },
		OnLLMExchange:       func(context.Context, output.LLMExchange) { calls["exchange"]++ },
		OnFinished:          func(context.Context, agentloop.RunResult) { calls["finished"]++ },
		PullInboundMessages: func(context.Context) ([]output.LLMMessage, error) {
			calls["pull"]++
			return nil, nil
		},
		OnTurn: func(context.Context, agentloop.TurnEvent) { calls["turn"]++ },
	}

	loop := agentloop.TrackUsage(everyEventLoop{}, &fakeUsageRepo{}, nil, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Events: events}); err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, name := range []string{
		"append", "delta", "announced", "call", "result", "exchange", "finished", "pull", "turn",
	} {
		if calls[name] == 0 {
			t.Errorf("%s was not forwarded through TrackUsage", name)
		}
	}
}

// everyEventLoop fires every callback once so a dropped field shows up.
type everyEventLoop struct{}

func (everyEventLoop) Run(ctx context.Context, in agentloop.RunInput) (agentloop.RunResult, error) {
	e := in.Events
	if e == nil {
		return agentloop.RunResult{}, nil
	}
	if e.OnConversationAppend != nil {
		_ = e.OnConversationAppend(ctx, output.LLMMessage{})
	}
	if e.OnContentDelta != nil {
		e.OnContentDelta(ctx, "d")
	}
	if e.OnToolCallAnnounced != nil {
		e.OnToolCallAnnounced(ctx, "id", "name")
	}
	if e.OnToolCall != nil {
		e.OnToolCall(ctx, agentloop.ToolCallEvent{})
	}
	if e.OnToolResult != nil {
		e.OnToolResult(ctx, agentloop.ToolResultEvent{})
	}
	if e.OnLLMExchange != nil {
		e.OnLLMExchange(ctx, output.LLMExchange{Iteration: 1})
	}
	if e.PullInboundMessages != nil {
		_, _ = e.PullInboundMessages(ctx)
	}
	if e.OnTurn != nil {
		e.OnTurn(ctx, agentloop.TurnEvent{Iteration: 1})
	}
	if e.OnFinished != nil {
		e.OnFinished(ctx, agentloop.RunResult{})
	}
	return agentloop.RunResult{}, nil
}
