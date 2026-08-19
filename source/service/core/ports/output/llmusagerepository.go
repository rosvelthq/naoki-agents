package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmusage"
)

// FinalizeTurnInput is the authoritative metering close for one agentloop.Run.
//
// RecordMessage may already have written the same iterations (crash durability).
// FinalizeTurn upserts those rows, completes the turn, and bumps the plate in one TX.
type FinalizeTurnInput struct {
	// TurnID from StartTurn. Empty triggers late create from Attr inside the TX
	// (StartTurn failed or was skipped).
	TurnID string
	Attr   llmusage.Attribution
	// Messages are the billed LLM calls for this turn (may be empty on hard fail).
	Messages []llmusage.Message
	Patch    llmusage.Turn
}

// LLMUsageRepository persists agent-loop token/cost metering.
//
// Vocabulary: turn = one agentloop.Run; message = one LLM SendMessage.
// Money is cost_micros (int64, 1e6 per major unit) + currency_code (ISO 4217).
// Message calculation provenance is append-only so corrections never rewrite
// raw usage or the source pricing/FX/credit rows.
type LLMUsageRepository interface {
	// StartTurn opens an in-progress turn (best-effort observability).
	// Crash durability is RecordMessage; plate/invoice close is FinalizeTurn.
	StartTurn(ctx context.Context, attr llmusage.Attribution) (llmusage.Turn, error)
	// FinalizeTurn writes messages, completes the turn, and bumps the plate in one TX.
	// Idempotent: a second call for an already-completed turn does not re-bump the plate.
	FinalizeTurn(ctx context.Context, in FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error)
	// RecordMessage persists one billed LLM call as soon as it happens (crash durability).
	// FinalizeTurn sees the same (turn, iteration) as an immutable retry and does not
	// rewrite raw tokens, model identity, pricing state, or the initial calculation.
	RecordMessage(ctx context.Context, msg llmusage.Message) error
	// ListOpenTurns returns in-progress turns started before `startedBefore` (oldest first).
	ListOpenTurns(ctx context.Context, startedBefore time.Time, limit int) ([]llmusage.Turn, error)
	// RecoverOpenTurns completes stale in-progress turns from persisted messages
	// and bumps their plates. Turns started at or after `startedBefore` are left
	// running. Returns how many turns were closed.
	RecoverOpenTurns(ctx context.Context, startedBefore time.Time, limit int) (int, error)
	// SumPlate returns tenant+currency-scoped lifetime totals for one plate (UI).
	SumPlate(ctx context.Context, organizationID, plateKind, plateID, currencyCode string) (llmusage.PlateTotals, error)
	// SumOrganization totals completed turns for one tenant+currency in [from, to).
	// Zero from/to is unbounded on that side. Incomplete turns are excluded.
	SumOrganization(ctx context.Context, organizationID, currencyCode string, from, to time.Time) (llmusage.PeriodTotals, error)
}
