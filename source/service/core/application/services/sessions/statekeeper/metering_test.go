package statekeeper

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/llmspendlimits"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

type keeperUsageRepo struct {
	output.LLMUsageRepository
	started   []llmusage.Attribution
	messages  []llmusage.Message
	finalized []output.FinalizeTurnInput
	totals    llmusage.PeriodTotals
	orgID     string
}

func (r *keeperUsageRepo) StartTurn(_ context.Context, attr llmusage.Attribution) (llmusage.Turn, error) {
	r.started = append(r.started, attr)
	return llmusage.Turn{ID: "usage-1"}, nil
}

func (r *keeperUsageRepo) RecordMessage(_ context.Context, msg llmusage.Message) error {
	r.messages = append(r.messages, msg)
	return nil
}

func (r *keeperUsageRepo) FinalizeTurn(_ context.Context, in output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	r.finalized = append(r.finalized, in)
	return llmusage.Turn{ID: in.TurnID}, llmusage.PlateTotals{}, nil
}

func (r *keeperUsageRepo) SumOrganization(_ context.Context, orgID, _ string, _, _ time.Time) (llmusage.PeriodTotals, error) {
	r.orgID = orgID
	return r.totals, nil
}

type keeperLimits struct {
	output.LLMSpendLimitRepository
	limit llmspendlimit.Limit
}

func (r keeperLimits) Get(context.Context, string) (llmspendlimit.Limit, error) {
	return r.limit, nil
}

func TestKeepRecordsPricedUsageWithSessionAttribution(t *testing.T) {
	catalog := appvars.NewRegistry()
	effective := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := catalog.Replace(appvars.SnapshotData{
		Models: []appvars.LLMModel{{
			ID: "m1", Provider: "p", Key: "KEEPER", Model: "keeper", Release: "1",
			MaxTokenCapacity: 100_000, SoftCapacityLimitPercentage: 100, PublishedAt: effective,
		}},
		Pricings: []appvars.LLMModelPricing{{
			ID: "price-1", ModelID: "m1", Tier: "OFF_PEAK", Currency: "USD",
			CPMICMScaled: 1_000_000, CPMOutScaled: 2_000_000, ScaleFactor: 1_000_000, EffectiveFrom: effective,
		}},
		Conversions: []appvars.USDConversion{{ID: "fx-1", Currency: "USD", ConversionRateScaled: 1_000_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
		Credits:     []appvars.USDCredit{{ID: "credit-1", USDPerCreditScaled: 10_000, ScaleFactor: 1_000_000, EffectiveFrom: effective}},
	}); err != nil {
		t.Fatal(err)
	}
	usage := output.LLMTokenUsage{Model: "p/keeper", PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120}
	llm := &fakeLLM{reply: `{"title":"Login redirect","summary":"Fixed redirect."}`, usage: usage}
	h := &fakeHistory{}
	repo := &keeperUsageRepo{}
	svc := newTestService(llm, h, &ticketStore{}, "p/keeper")
	svc.completer = agentloop.NewMeteredCompleter(repo, catalog, nil).WithMonthlyLimit(llmspendlimits.New(keeperLimits{}, repo))
	tr := turn()
	tr.ProjectID, tr.AccountID = "project-1", "account-1"
	if err := svc.keep(context.Background(), tr); err != nil {
		t.Fatal(err)
	}
	if len(repo.started) != 1 || len(repo.messages) != 1 || len(repo.finalized) != 1 {
		t.Fatalf("usage writes: starts=%d messages=%d finalizations=%d", len(repo.started), len(repo.messages), len(repo.finalized))
	}
	attr := repo.finalized[0].Attr
	if attr.OrganizationID != tr.OrganizationID || attr.ProjectID != tr.ProjectID || attr.AccountID != tr.AccountID ||
		attr.TurnKind != llmusage.TurnKindSession || attr.PlateKind != llmusage.PlateTicket || attr.PlateID != tr.TicketID {
		t.Fatalf("attribution = %+v", attr)
	}
	m := repo.messages[0]
	if m.TurnID != "usage-1" || m.OrganizationID != tr.OrganizationID || m.Iteration != 1 || m.Model != "p/keeper" ||
		m.PromptTokens != 100 || m.CompletionTokens != 20 || m.TotalTokens != 120 || m.CredentialSource != llmusage.CredentialSourcePlatform ||
		m.PricingStatus != llmusage.PricingStatusPriced || m.PricingError != "" || m.PricedAt == nil ||
		m.ModelPricingID != "price-1" || m.ConversionID != "fx-1" || m.USDCreditID != "credit-1" ||
		m.CostScaled != 140 || m.CostScaleFactor != 1_000_000 || m.CreditsScaled != 14_000 || m.CreditsScaleFactor != 1_000_000 || m.CurrencyCode != "USD" {
		t.Fatalf("message = %+v", m)
	}
	fin := repo.finalized[0]
	if fin.Patch.CostScaled != m.CostScaled || fin.Patch.CreditsScaled != m.CreditsScaled || fin.Patch.TotalTokens != 120 || fin.Patch.IterationCount != 1 || len(fin.Messages) != 1 {
		t.Fatalf("finalization = %+v", fin)
	}
	if llm.calls != 1 || len(h.stored(t)) != 1 {
		t.Fatal("keeper did not complete its normal state update")
	}
}

func TestKeepRefusesOverMonthlyLimitBeforeProviderOrWrites(t *testing.T) {
	for _, dimension := range []string{"tokens", "credits"} {
		t.Run(dimension, func(t *testing.T) {
			cap := int64(100)
			limit := llmspendlimit.Limit{}
			if dimension == "tokens" {
				limit.MonthlyTokenLimit = &cap
			} else {
				limit.MonthlyCreditLimitScaled = &cap
			}
			repo := &keeperUsageRepo{totals: llmusage.PeriodTotals{TotalTokens: 101, CreditsScaled: 101}}
			llm, h := &fakeLLM{}, &fakeHistory{}
			tickets := &ticketStore{}
			svc := newTestService(llm, h, tickets, "keeper/model")
			svc.completer = agentloop.NewMeteredCompleter(repo, nil, nil).WithMonthlyLimit(llmspendlimits.New(keeperLimits{limit: limit}, repo))
			err := svc.keep(context.Background(), turn())
			var reached *llmspendlimit.ErrMonthlyLimitReached
			if !errors.As(err, &reached) || reached.Dimension != dimension || repo.orgID != turn().OrganizationID {
				t.Fatalf("limit error = %v, org = %q", err, repo.orgID)
			}
			if llm.calls != 0 || len(repo.started) != 0 || len(repo.messages) != 0 || len(repo.finalized) != 0 || len(h.stored(t)) != 0 || tickets.updates != 0 {
				t.Fatal("refused call reached the provider or wrote usage/state/ticket")
			}
		})
	}
}
