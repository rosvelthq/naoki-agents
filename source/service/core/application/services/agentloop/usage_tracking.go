package agentloop

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

const (
	finalizeAttempts = 5
	finalizeTimeout  = 20 * time.Second
)

// TrackUsage wraps an AgentLoop so every Run persists message-level and
// turn-level token/cost metering.
//
// Design (billing-grade):
//   - StartTurn is best-effort (in-progress visibility).
//   - Each OnTurn also RecordMessage's (crash durability; ON CONFLICT upserts).
//   - FinalizeTurn is the authoritative close (upsert messages + complete + plate)
//     with retries under a detached context so client disconnect cannot drop spend.
//   - The hot pricing catalog computes fixed-point native and USD cost, then
//     attaches immutable pricing/FX/credit-rule IDs. A catalog miss is persisted
//     explicitly as unpriced for reconciliation; provider floats never bill.
func TrackUsage(inner AgentLoop, repo output.LLMUsageRepository, pricing output.LLMPricingCatalog, logger output.Logger) AgentLoop {
	if inner == nil {
		panic("agentloop: TrackUsage requires an inner loop")
	}
	if repo == nil {
		return inner
	}
	if logger == nil {
		logger = output.Discard
	}
	return &usageTrackedLoop{inner: inner, repo: repo, pricing: pricing, logger: logger}
}

type usageTrackedLoop struct {
	inner   AgentLoop
	repo    output.LLMUsageRepository
	pricing output.LLMPricingCatalog
	logger  output.Logger
}

func (t *usageTrackedLoop) Run(ctx context.Context, in RunInput) (RunResult, error) {
	attr := llmusage.NormalizeAttribution(in.Usage)
	if attr.Model == "" {
		attr.Model = in.Options.Model
	}
	ctx = input.WithContextOrganizationID(ctx, attr.OrganizationID)

	meterCtx := context.WithoutCancel(ctx)

	turnID := ""
	if turn, err := t.repo.StartTurn(meterCtx, attr); err != nil {
		t.logger.Log(domainlog.NewError("agentloop: llm usage start turn failed; will late-finalize",
			domainlog.Fields("turn_kind", attr.TurnKind, "plate_kind", attr.PlateKind, "err", err.Error())))
	} else {
		turnID = turn.ID
	}

	var (
		msgs                           []llmusage.Message
		promptTokens, completionTokens int
		cacheRead, cacheCreate         int
		costParts, creditParts         []llmusage.Money
		pricedMessages                 int
	)

	orig := in.Events
	if orig == nil {
		orig = &RunEvents{}
	}
	in.Events = &RunEvents{
		OnConversationAppend: orig.OnConversationAppend,
		OnContentDelta:       orig.OnContentDelta,
		OnToolCallAnnounced:  orig.OnToolCallAnnounced,
		OnToolCall:           orig.OnToolCall,
		OnToolResult:         orig.OnToolResult,
		PullInboundMessages:  orig.PullInboundMessages,
		ShouldStop:           orig.ShouldStop,
		OnTurn: func(c context.Context, ev TurnEvent) {
			messageModel := attr.Model
			credentialSource := llmusage.CredentialSourcePlatform
			var byokErr *output.ErrBYOKCredentialFailed
			if ev.Response != nil && ev.Response.Usage.CredentialSource == output.CredentialSourceOrg {
				credentialSource = llmusage.CredentialSourceOrg
			} else if errors.As(ev.Err, &byokErr) {
				credentialSource = llmusage.CredentialSourceOrg
			}
			if credentialSource == llmusage.CredentialSourceOrg {
				attr.CredentialSource = credentialSource
			}
			msg := llmusage.Message{
				OrganizationID:   attr.OrganizationID,
				Iteration:        ev.Iteration,
				Model:            attr.Model,
				CurrencyCode:     attr.CurrencyCode,
				PricingStatus:    llmusage.PricingStatusUnpriced,
				PricingError:     llmusage.PricingErrorCatalogMiss,
				CredentialSource: credentialSource,
			}
			if ev.Err != nil {
				msg.Error = llmusage.MessageErrorFailed
			}
			if ev.Response != nil {
				u := ev.Response.Usage
				if u.Model != "" {
					messageModel = u.Model
					msg.Model = u.Model
				}
				msg.PromptTokens = u.PromptTokens
				msg.CompletionTokens = u.CompletionTokens
				msg.TotalTokens = u.TotalTokens
				msg.CacheReadTokens = u.CacheReadTokens
				msg.CacheCreationTokens = u.CacheCreationTokens
				if t.pricing != nil {
					quote, pricingErr := t.pricing.QuoteLLMUsage(appvars.PriceInput{
						Model: messageModel, At: time.Now().UTC(),
						PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens,
						CacheReadTokens: u.CacheReadTokens, CacheCreationTokens: u.CacheCreationTokens,
					})
					if pricingErr == nil {
						pricedAt := quote.PricedAt
						msg.ModelPricingID = quote.ModelPricingID
						msg.ConversionID = quote.ConversionID
						msg.USDCreditID = quote.USDCreditID
						msg.CostScaled = quote.CostScaled
						msg.CostScaleFactor = quote.CostScaleFactor
						msg.CreditsScaled = quote.CreditsScaled
						msg.CreditsScaleFactor = quote.CreditsScaleFactor
						msg.CurrencyCode = quote.CurrencyCode
						msg.PricedAt = &pricedAt
						msg.PricingStatus = llmusage.PricingStatusPriced
						msg.PricingError = ""
						if credentialSource == llmusage.CredentialSourceOrg {
							msg.CreditsScaled = 0
						}
						attr.CurrencyCode = quote.CurrencyCode
						pricedMessages++
					} else if errors.Is(pricingErr, appvars.ErrCatalogAmbiguous) {
						msg.PricingError = llmusage.PricingErrorAmbiguous
					}
				}
				msg.FinishReason = string(ev.Response.FinishReason)
				promptTokens += u.PromptTokens
				completionTokens += u.CompletionTokens
				cacheRead += u.CacheReadTokens
				cacheCreate += u.CacheCreationTokens
				costParts = append(costParts, llmusage.Money{Scaled: msg.CostScaled, Factor: msg.CostScaleFactor})
				creditParts = append(creditParts, llmusage.Money{Scaled: msg.CreditsScaled, Factor: msg.CreditsScaleFactor})
			}
			msg.TurnID = turnID
			msgs = append(msgs, msg)
			if turnID != "" {
				if recErr := t.repo.RecordMessage(meterCtx, msg); recErr != nil {
					t.logger.Log(domainlog.NewError("agentloop: llm usage record message failed",
						domainlog.Fields("turn_id", turnID, "iteration", msg.Iteration, "err", recErr.Error())))
				}
			}
			if orig.OnTurn != nil {
				orig.OnTurn(c, ev)
			}
		},
		OnFinished: orig.OnFinished,
	}

	result, runErr := t.inner.Run(ctx, in)
	attr.Model = resolvedModel(attr.Model, result.Model)
	for i := range msgs {
		if msgs[i].Model == "" {
			msgs[i].Model = attr.Model
		}
	}

	costMoney := llmusage.SumCanonicalCosts(costParts...)
	creditMoney := llmusage.SumCanonicalCredits(creditParts...)

	patch := llmusage.Turn{
		Model:               attr.Model,
		StopReason:          string(result.StopReason),
		IterationCount:      result.IterationCount,
		PromptTokens:        promptTokens,
		CompletionTokens:    completionTokens,
		TotalTokens:         result.TokensUsed,
		CacheReadTokens:     cacheRead,
		CacheCreationTokens: cacheCreate,
		CostScaled:          costMoney.Scaled,
		CostScaleFactor:     costMoney.Factor,
		CreditsScaled:       creditMoney.Scaled,
		CreditsScaleFactor:  creditMoney.Factor,
		CurrencyCode:        attr.CurrencyCode,
	}

	finalizeCtx, cancel := context.WithTimeout(meterCtx, finalizeTimeout)
	defer cancel()

	fin, finalizeErr := t.finalizeWithRetry(finalizeCtx, output.FinalizeTurnInput{
		TurnID:   turnID,
		Attr:     attr,
		Messages: msgs,
		Patch:    patch,
	})
	result.CostScaled = costMoney.Scaled
	result.Currency = llmusage.NormalizeCurrencyCode(attr.CurrencyCode)
	result.CreditsScaled = creditMoney.Scaled
	result.CreditsScaleFactor = creditMoney.Factor
	if pricedMessages > 0 {
		result.CostUSD = llmusage.ScaledToMajor(costMoney.Scaled)
	}

	if finalizeErr != nil {
		t.logger.Log(domainlog.NewError("agentloop: llm usage finalize failed after retries",
			domainlog.Fields(
				"turn_id", turnID,
				"turn_kind", attr.TurnKind,
				"plate_kind", attr.PlateKind,
				"plate_id", attr.PlateID,
				"organization_id", attr.OrganizationID,
				"currency_code", attr.CurrencyCode,
				"iteration_count", result.IterationCount,
				"total_tokens", result.TokensUsed,
				"cost_scaled", costMoney.Scaled,
				"cost_scale_factor", costMoney.Factor,
				"credits_scaled", creditMoney.Scaled,
				"credits_scale_factor", creditMoney.Factor,
				"message_count", len(msgs),
				"err", finalizeErr.Error(),
			)))
	} else {
		result.UsageTurnID = fin.turnID
		result.PlateTokensUsed = fin.totals.TotalTokens
		result.PlateCostScaled = fin.totals.CostScaled
		result.PlateCurrency = fin.totals.CurrencyCode
		result.PlateCreditsScaled = fin.totals.CreditsScaled
		if result.PlateCurrency == "" {
			result.PlateCurrency = result.Currency
		}
	}

	return result, runErr
}

type finalizeResult struct {
	turnID string
	totals llmusage.PlateTotals
}

func (t *usageTrackedLoop) finalizeWithRetry(ctx context.Context, in output.FinalizeTurnInput) (finalizeResult, error) {
	var lastErr error
	for attempt := 0; attempt < finalizeAttempts; attempt++ {
		if attempt > 0 {
			delay := time.Duration(1<<uint(attempt-1)) * 50 * time.Millisecond
			if delay > 2*time.Second {
				delay = 2 * time.Second
			}
			select {
			case <-ctx.Done():
				if lastErr != nil {
					return finalizeResult{}, lastErr
				}
				return finalizeResult{}, ctx.Err()
			case <-time.After(delay):
			}
		}
		turn, totals, err := t.repo.FinalizeTurn(ctx, in)
		if err == nil {
			return finalizeResult{turnID: turn.ID, totals: totals}, nil
		}
		lastErr = err
	}
	return finalizeResult{}, lastErr
}

func resolvedModel(attrModel, resultModel string) string {
	if attrModel != "" {
		return attrModel
	}
	return resultModel
}
