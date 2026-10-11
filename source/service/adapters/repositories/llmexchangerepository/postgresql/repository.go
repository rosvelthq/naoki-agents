package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.LLMExchangeRecorder = (*Repository)(nil)
var _ output.LLMExchangeReader = (*Repository)(nil)
var _ output.LLMExchangeSweeper = (*Repository)(nil)

const (
	defaultRetention = 72 * time.Hour
	defaultListLimit = 200
	maxListLimit     = 1000
)

type Repository struct {
	pg        *postgresql.Client
	retention time.Duration
}

// NewRepository creates an ephemeral exchange trace store. Non-positive retention
// uses 72 hours so traces can never become an unbounded store by accident.
func NewRepository(pg *postgresql.Client, retention time.Duration) *Repository {
	if pg == nil || pg.DB == nil {
		panic("llmexchangerepository: postgres client is required")
	}
	if retention <= 0 {
		retention = defaultRetention
	}
	return &Repository{pg: pg, retention: retention}
}

const insertExchangeSQL = `
	INSERT INTO orc_llm_exchanges (
		organization_id, thread_id, turn_id, iteration,
		requested_model, served_model, reasoning_level,
		system_prompt, tool_names, message_count, request_bytes,
		content, reasoning_content, finish_reason, tool_call_names,
		prompt_tokens, completion_tokens, total_tokens, llm_elapsed_ms,
		error, started_at, expires_at
	) VALUES (
		NULLIF($1, '')::uuid, NULLIF($2, ''), NULLIF($3, ''), $4,
		NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''),
		$8, $9, $10, $11,
		$12, $13, NULLIF($14, ''), $15,
		$16, $17, $18, $19,
		NULLIF($20, ''), $21, $22
	)`

const listExchangesByThreadSQL = `
	SELECT
		organization_id, thread_id, turn_id, iteration,
		requested_model, served_model, reasoning_level,
		system_prompt, tool_names, message_count, request_bytes,
		content, reasoning_content, finish_reason, tool_call_names,
		prompt_tokens, completion_tokens, total_tokens, llm_elapsed_ms,
		error, started_at
	FROM orc_llm_exchanges
	WHERE organization_id = $1::uuid
		AND thread_id = $2
		AND expires_at > now()
	ORDER BY started_at ASC, iteration ASC
	LIMIT $3`

// RecordExchange persists one completed provider exchange for later diagnosis.
func (r *Repository) RecordExchange(ctx context.Context, ex output.LLMExchange) error {
	// A zero StartedAt would put expires_at in year 1, so the row would be
	// written and immediately invisible to every read — a trace that is there
	// and cannot be found is worse than one that was never written. The
	// decorator fills a start time, but this store does not get to assume it.
	startedAt := ex.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}

	_, err := r.pg.Conn(ctx).ExecContext(ctx, insertExchangeSQL,
		ex.OrganizationID, ex.ThreadID, ex.TurnID, ex.Iteration,
		ex.RequestedModel, ex.ServedModel, ex.ReasoningLevel,
		ex.SystemPrompt, textArray(ex.ToolNames), ex.MessageCount, ex.RequestBytes,
		ex.Content, ex.ReasoningContent, ex.FinishReason, textArray(ex.ToolCallNames),
		ex.PromptTokens, ex.CompletionTokens, ex.TotalTokens, ex.LLMElapsed.Milliseconds(),
		ex.Error, startedAt, startedAt.Add(r.retention),
	)
	if err != nil {
		return fmt.Errorf("record LLM exchange: %w", err)
	}
	return nil
}

// ListExchangesByThread returns unexpired exchanges for a tenant's thread, oldest first.
func (r *Repository) ListExchangesByThread(ctx context.Context, organizationID, threadID string, limit int) ([]output.LLMExchange, error) {
	limit = normalizeListLimit(limit)
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, listExchangesByThreadSQL, organizationID, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list LLM exchanges by thread: %w", err)
	}
	defer rows.Close()

	var exchanges []output.LLMExchange
	for rows.Next() {
		ex, err := scanExchange(rows)
		if err != nil {
			return nil, err
		}
		exchanges = append(exchanges, ex)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate LLM exchanges by thread: %w", err)
	}
	return exchanges, nil
}

// DeleteExpired is the retention sweep (output.LLMExchangeSweeper), kept off
// the recorder and reader ports so neither the agent loop nor a read surface
// can reach it.
func (r *Repository) DeleteExpired(ctx context.Context) (int64, error) {
	result, err := r.pg.Conn(ctx).ExecContext(ctx, `
		DELETE FROM orc_llm_exchanges
		WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("delete expired LLM exchanges: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count deleted LLM exchanges: %w", err)
	}
	return count, nil
}

// textArray binds a slice as a Postgres array that is empty rather than null.
//
// pq.Array of a nil slice sends NULL, and a NULL parameter overrides the
// column's DEFAULT '{}' — so a turn with no tools offered, or an answer with no
// tool calls, violated the NOT NULL constraint and the trace was dropped. The
// loop kept running, because a failed trace must never fail a run, so the only
// symptom was an error line and a missing row. The empty array is also the
// honest value: "no tools travelled" is a fact, not an absence of one.
func textArray(values []string) any {
	if values == nil {
		return pq.Array([]string{})
	}
	return pq.Array(values)
}

func normalizeListLimit(limit int) int {
	if limit <= 0 {
		return defaultListLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
}

type exchangeScanner interface {
	Scan(dest ...any) error
}

func scanExchange(row exchangeScanner) (output.LLMExchange, error) {
	var ex output.LLMExchange
	var organizationID, threadID, turnID sql.NullString
	var requestedModel, servedModel, reasoningLevel sql.NullString
	var finishReason, providerError sql.NullString
	var elapsedMS int64

	err := row.Scan(
		&organizationID, &threadID, &turnID, &ex.Iteration,
		&requestedModel, &servedModel, &reasoningLevel,
		&ex.SystemPrompt, pq.Array(&ex.ToolNames), &ex.MessageCount, &ex.RequestBytes,
		&ex.Content, &ex.ReasoningContent, &finishReason, pq.Array(&ex.ToolCallNames),
		&ex.PromptTokens, &ex.CompletionTokens, &ex.TotalTokens, &elapsedMS,
		&providerError, &ex.StartedAt,
	)
	if err != nil {
		return output.LLMExchange{}, fmt.Errorf("scan LLM exchange: %w", err)
	}

	ex.OrganizationID = organizationID.String
	ex.ThreadID = threadID.String
	ex.TurnID = turnID.String
	ex.RequestedModel = requestedModel.String
	ex.ServedModel = servedModel.String
	ex.ReasoningLevel = reasoningLevel.String
	ex.FinishReason = finishReason.String
	ex.Error = providerError.String
	ex.LLMElapsed = time.Duration(elapsedMS) * time.Millisecond
	return ex, nil
}
