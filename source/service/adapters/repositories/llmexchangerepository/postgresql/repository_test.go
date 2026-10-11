package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/llmexchangerepository/postgresql"
	"naokiagents/service/core/ports/output"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestRecordExchange_WritesExpiryAndElapsedMilliseconds(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	retention := 72 * time.Hour
	r := repo.NewRepository(pg.New(db), retention)
	startedAt := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	ex := output.LLMExchange{
		OrganizationID: "org-1", ThreadID: "thread-1", TurnID: "run-1", Iteration: 2,
		RequestedModel: "requested", ServedModel: "served", ReasoningLevel: "high",
		SystemPrompt: "system", ToolNames: []string{"search"}, MessageCount: 3, RequestBytes: 42,
		Content: "answer", ReasoningContent: "reasoning", FinishReason: "stop", ToolCallNames: []string{"search"},
		PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, LLMElapsed: 1500 * time.Millisecond,
		Error: "", StartedAt: startedAt,
	}

	mock.ExpectExec("INSERT INTO orc_llm_exchanges").
		WithArgs(
			"org-1", "thread-1", "run-1", 2,
			"requested", "served", "high",
			"system", pq.Array([]string{"search"}), 3, 42,
			"answer", "reasoning", "stop", pq.Array([]string{"search"}),
			10, 5, 15, int64(1500),
			"", startedAt, startedAt.Add(retention),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := r.RecordExchange(context.Background(), ex); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListExchangesByThread_ClampsLimitAndReconstructsElapsed(t *testing.T) {
	for _, tc := range []struct {
		name       string
		inputLimit int
		wantLimit  int
	}{
		{name: "default for non-positive", inputLimit: 0, wantLimit: 200},
		{name: "maximum", inputLimit: 1001, wantLimit: 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			r := repo.NewRepository(pg.New(db), time.Hour)
			startedAt := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

			mock.ExpectQuery("SELECT").
				WithArgs("org-1", "thread-1", tc.wantLimit).
				WillReturnRows(sqlmock.NewRows([]string{
					"organization_id", "thread_id", "turn_id", "iteration",
					"requested_model", "served_model", "reasoning_level",
					"system_prompt", "tool_names", "message_count", "request_bytes",
					"content", "reasoning_content", "finish_reason", "tool_call_names",
					"prompt_tokens", "completion_tokens", "total_tokens", "llm_elapsed_ms",
					"error", "started_at",
				}).AddRow(
					"org-1", "thread-1", "run-1", 2,
					"requested", "served", "high",
					"system", "{search}", 3, 42,
					"answer", "reasoning", "stop", "{search}",
					10, 5, 15, int64(1500),
					"", startedAt,
				))

			got, err := r.ListExchangesByThread(context.Background(), "org-1", "thread-1", tc.inputLimit)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("len(got) = %d, want 1", len(got))
			}
			if got[0].LLMElapsed != 1500*time.Millisecond {
				t.Fatalf("LLMElapsed = %s, want 1.5s", got[0].LLMElapsed)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeleteExpired_ReturnsDeletedCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db), time.Hour)
	mock.ExpectExec("DELETE FROM orc_llm_exchanges").WillReturnResult(sqlmock.NewResult(0, 3))

	count, err := r.DeleteExpired(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count = %d, want 3", count)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
