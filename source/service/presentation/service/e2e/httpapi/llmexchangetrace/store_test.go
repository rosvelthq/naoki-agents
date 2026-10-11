//go:build integration

package llmexchangetrace

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	llmexchangerepo "naokiagents/service/adapters/repositories/llmexchangerepository/postgresql"
	llmexchangereaper "naokiagents/service/adapters/workers/llmexchangereaper"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// These run against the real Postgres, not sqlmock. What sqlmock cannot tell us
// is whether the SQL is valid, whether the columns exist, whether TEXT[] round
// trips, and whether the NULLIF/::uuid casts behave — every one of which is a
// boot-time or first-write failure in production and green in a mock.

func realStore(t *testing.T, retention time.Duration) *llmexchangerepo.Repository {
	t.Helper()
	deps := integration.Dependencies(t)
	if deps.DB == nil {
		t.Fatal("integration harness has no database")
	}
	return llmexchangerepo.NewRepository(postgresql.New(deps.DB), retention)
}

func orgForTest(t *testing.T) string {
	t.Helper()
	srv := newServer(t)
	_, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("exchange-trace-%d", time.Now().UnixNano()))
	return orgID
}

func sampleExchange(orgID, threadID string, iteration int, startedAt time.Time) output.LLMExchange {
	return output.LLMExchange{
		OrganizationID:   orgID,
		ThreadID:         threadID,
		TurnID:           "turn-correlation-1",
		Iteration:        iteration,
		RequestedModel:   "gemini/gemini-3.8-flash",
		ServedModel:      "gemini-3.8-flash",
		ReasoningLevel:   "LOW",
		SystemPrompt:     "eres un agente de naoki",
		ToolNames:        []string{"naoki_read_file", "naoki_edit_file"},
		MessageCount:     3,
		RequestBytes:     13956,
		Content:          "cambié el color del botón a azul",
		ReasoningContent: "el usuario pidió un cambio trivial",
		FinishReason:     "stop",
		ToolCallNames:    []string{"naoki_edit_file"},
		PromptTokens:     10533,
		CompletionTokens: 212,
		TotalTokens:      10745,
		LLMElapsed:       29908 * time.Millisecond,
		StartedAt:        startedAt,
	}
}

func TestE2E_ExchangeStore_RoundTripsThroughRealPostgres(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	startedAt := time.Now().UTC().Truncate(time.Millisecond)

	want := sampleExchange(orgID, threadID, 1, startedAt)
	if err := store.RecordExchange(context.Background(), want); err != nil {
		t.Fatalf("record exchange: %v", err)
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("exchanges read back = %d, want 1", len(got))
	}
	ex := got[0]

	if ex.SystemPrompt != want.SystemPrompt {
		t.Errorf("system prompt = %q, want %q", ex.SystemPrompt, want.SystemPrompt)
	}
	if ex.Content != want.Content || ex.ReasoningContent != want.ReasoningContent {
		t.Errorf("answer did not round trip: content=%q reasoning=%q", ex.Content, ex.ReasoningContent)
	}
	// TEXT[] is the column type most likely to be silently wrong: a driver that
	// cannot bind it fails at the first write, never in a mock.
	if len(ex.ToolNames) != 2 || ex.ToolNames[0] != "naoki_read_file" || ex.ToolNames[1] != "naoki_edit_file" {
		t.Errorf("tool names = %v, want the two offered, in order", ex.ToolNames)
	}
	if len(ex.ToolCallNames) != 1 || ex.ToolCallNames[0] != "naoki_edit_file" {
		t.Errorf("tool call names = %v, want [naoki_edit_file]", ex.ToolCallNames)
	}
	if ex.RequestedModel != want.RequestedModel || ex.ServedModel != want.ServedModel {
		t.Errorf("models did not round trip: requested=%q served=%q", ex.RequestedModel, ex.ServedModel)
	}
	if ex.ReasoningLevel != "LOW" {
		t.Errorf("reasoning level = %q, want LOW", ex.ReasoningLevel)
	}
	if ex.LLMElapsed != want.LLMElapsed {
		t.Errorf("elapsed = %s, want %s (millisecond column round trip)", ex.LLMElapsed, want.LLMElapsed)
	}
	if ex.TotalTokens != want.TotalTokens || ex.MessageCount != want.MessageCount || ex.RequestBytes != want.RequestBytes {
		t.Errorf("counters did not round trip: %+v", ex)
	}
	if ex.TurnID != want.TurnID {
		t.Errorf("turn id = %q, want %q", ex.TurnID, want.TurnID)
	}
	if !ex.StartedAt.Equal(startedAt) {
		t.Errorf("started at = %s, want %s", ex.StartedAt, startedAt)
	}
}

func TestE2E_ExchangeStore_ScopesReadsToTheOwningOrganization(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	mine := orgForTest(t)
	theirs := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())

	if err := store.RecordExchange(context.Background(),
		sampleExchange(mine, threadID, 1, time.Now().UTC())); err != nil {
		t.Fatalf("record exchange: %v", err)
	}

	// Same thread id, different tenant: a trace carries a system prompt, so a
	// read that leaked across organizations would be the worst kind of leak.
	got, err := store.ListExchangesByThread(context.Background(), theirs, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("another organization read %d exchange(s) of this thread", len(got))
	}
}

func TestE2E_ExchangeStore_OrdersAThreadOldestFirst(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	base := time.Now().UTC().Add(-time.Minute)

	// Written out of order on purpose: the reader, not the writer, owns the order.
	for _, iter := range []int{3, 1, 2} {
		ex := sampleExchange(orgID, threadID, iter, base.Add(time.Duration(iter)*time.Second))
		if err := store.RecordExchange(context.Background(), ex); err != nil {
			t.Fatalf("record exchange %d: %v", iter, err)
		}
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("exchanges read back = %d, want 3", len(got))
	}
	for i, want := range []int{1, 2, 3} {
		if got[i].Iteration != want {
			t.Fatalf("position %d is iteration %d, want %d: a trace out of order cannot be read as a conversation",
				i, got[i].Iteration, want)
		}
	}
}

func TestE2E_ExchangeStore_AnExpiredTraceIsInvisibleAndThenGone(t *testing.T) {
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())

	// A negative retention is not a configuration anyone would ship — the
	// repository clamps a non-positive one to its default. So the row is aged
	// by its own StartedAt instead: retention of a second, started two hours
	// ago, puts expires_at well in the past through the real code path.
	store := realStore(t, time.Second)
	ex := sampleExchange(orgID, threadID, 1, time.Now().UTC().Add(-2*time.Hour))
	if err := store.RecordExchange(context.Background(), ex); err != nil {
		t.Fatalf("record exchange: %v", err)
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("an expired trace is still readable: %d row(s)", len(got))
	}

	// Invisible is not deleted. The sweep is what makes the store ephemeral.
	reaper := llmexchangereaper.NewReaper(store, llmexchangereaper.Config{}, output.Discard)
	deleted, err := reaper.SweepOnce(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("sweep deleted %d rows; the expired trace is still on disk", deleted)
	}
	assertRowGone(t, orgID, threadID)
}

func TestE2E_ExchangeStore_TheSweepSparesALiveTrace(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())

	if err := store.RecordExchange(context.Background(),
		sampleExchange(orgID, threadID, 1, time.Now().UTC())); err != nil {
		t.Fatalf("record exchange: %v", err)
	}

	reaper := llmexchangereaper.NewReaper(store, llmexchangereaper.Config{}, output.Discard)
	if _, err := reaper.SweepOnce(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("the sweep took a live trace: %d row(s) left, want 1", len(got))
	}
	t.Cleanup(func() { deleteThreadRows(t, orgID, threadID) })
}

// The real chat path found this one, not the mocks: a turn that offers no tools
// and an answer that calls none leave both slices nil, pq.Array binds NULL, and
// NULL overrides the column's DEFAULT '{}'. The insert failed the NOT NULL
// constraint, the loop carried on by design, and the only trace of the missing
// trace was one error line. Written as the first exchange of a plain Q&A, which
// is the most common shape there is.
func TestE2E_ExchangeStore_RecordsATurnWithNoToolsAtAll(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	t.Cleanup(func() { deleteThreadRows(t, orgID, threadID) })

	bare := output.LLMExchange{
		OrganizationID: orgID,
		ThreadID:       threadID,
		TurnID:         "turn-correlation-bare",
		Iteration:      1,
		RequestedModel: "gemini/gemini-3.8-flash",
		SystemPrompt:   "eres un agente de naoki",
		Content:        "listo",
		FinishReason:   "stop",
		StartedAt:      time.Now().UTC(),
		// ToolNames and ToolCallNames deliberately nil.
	}
	if err := store.RecordExchange(context.Background(), bare); err != nil {
		t.Fatalf("record a tool-less exchange: %v", err)
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("exchanges read back = %d, want 1", len(got))
	}
	if n := len(got[0].ToolNames); n != 0 {
		t.Errorf("tool names came back with %d entries, want none", n)
	}
	if n := len(got[0].ToolCallNames); n != 0 {
		t.Errorf("tool call names came back with %d entries, want none", n)
	}
	if got[0].Content != "listo" {
		t.Errorf("content = %q, want the answer", got[0].Content)
	}
}

// An error turn stores no answer at all, so every text column is empty and the
// provider's failure is the only payload. It is also the turn most worth
// tracing, which makes it worth proving it stores.
func TestE2E_ExchangeStore_RecordsAFailedProviderCall(t *testing.T) {
	store := realStore(t, 72*time.Hour)
	orgID := orgForTest(t)
	threadID := fmt.Sprintf("thread-%d", time.Now().UnixNano())
	t.Cleanup(func() { deleteThreadRows(t, orgID, threadID) })

	failed := output.LLMExchange{
		OrganizationID: orgID,
		ThreadID:       threadID,
		TurnID:         "turn-correlation-failed",
		Iteration:      2,
		RequestedModel: "gemini/gemini-3.8-flash",
		SystemPrompt:   "eres un agente de naoki",
		Error:          "googleapi: Error 429: Resource exhausted",
		LLMElapsed:     180 * time.Second,
		StartedAt:      time.Now().UTC(),
	}
	if err := store.RecordExchange(context.Background(), failed); err != nil {
		t.Fatalf("record a failed exchange: %v", err)
	}

	got, err := store.ListExchangesByThread(context.Background(), orgID, threadID, 0)
	if err != nil {
		t.Fatalf("list exchanges: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("exchanges read back = %d, want 1", len(got))
	}
	if !strings.Contains(got[0].Error, "429") {
		t.Errorf("error = %q, want the provider's own text", got[0].Error)
	}
	if got[0].Content != "" || got[0].FinishReason != "" {
		t.Errorf("a failed call came back with an answer: %+v", got[0])
	}
	if got[0].LLMElapsed != 180*time.Second {
		t.Errorf("elapsed = %s, want 3m0s: how long a failure took is the point", got[0].LLMElapsed)
	}
}
