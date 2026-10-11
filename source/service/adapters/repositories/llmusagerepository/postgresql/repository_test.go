package postgresql_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
	pg "naokiagents/service/infrastructure/postgresql"
)

func turnRows(id string) *sqlmock.Rows {
	now := time.Now().UTC()
	return sqlmock.NewRows([]string{
		"id", "organization_id", "project_id", "account_id", "turn_kind", "plate_kind", "plate_id", "job_id",
		"model", "stop_reason", "iteration_count", "prompt_tokens", "completion_tokens", "total_tokens",
		"cache_read_tokens", "cache_creation_tokens", "cost_scaled", "cost_scale_factor",
		"credits_scaled", "credits_scale_factor", "currency_code", "credential_source",
		"started_at", "completed_at", "created_at", "updated_at",
	}).AddRow(
		id, "org-1", nil, nil, "chat", "thread", "thread-1", nil,
		"model-a", nil, 0, 0, 0, 0,
		0, 0, 0, int64(1_000_000), int64(0), int64(1_000_000), "USD", "platform", now, nil, now, now,
	)
}

func completedTurnRows(id string, micros int64) *sqlmock.Rows {
	now := time.Now().UTC()
	return sqlmock.NewRows([]string{
		"id", "organization_id", "project_id", "account_id", "turn_kind", "plate_kind", "plate_id", "job_id",
		"model", "stop_reason", "iteration_count", "prompt_tokens", "completion_tokens", "total_tokens",
		"cache_read_tokens", "cache_creation_tokens", "cost_scaled", "cost_scale_factor",
		"credits_scaled", "credits_scale_factor", "currency_code", "credential_source",
		"started_at", "completed_at", "created_at", "updated_at",
	}).AddRow(
		id, "org-1", nil, nil, "chat", "thread", "thread-1", nil,
		"model-a", "DONE", 1, 10, 5, 15,
		0, 0, micros, int64(1_000_000), int64(0), int64(1_000_000), "USD", "platform", now, now, now, now,
	)
}

func TestFinalizeTurn_WritesMessagesCompletesAndBumpsPlate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO orc_llm_usage_messages").
		WithArgs("turn-1", "org-1", 1, "model-a", 10, 5, 15, 0, 0, int64(20_000), "USD", "stop", "", "", "", "", nil, "unpriced", "catalog_miss", int64(1_000_000), int64(0), int64(1_000_000), "platform").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("UPDATE orc_llm_usage_turns SET").
		WillReturnRows(completedTurnRows("turn-1", 20_000))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_plates").WithArgs("turn-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"organization_id", "plate_kind", "plate_id", "currency_code", "turn_count",
			"prompt_tokens", "completion_tokens", "total_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow("org-1", "thread", "thread-1", "USD", 1, 10, 5, 15, 0, int64(1_000_000), int64(0), int64(1_000_000), 1))
	mock.ExpectCommit()

	turn, plate, err := r.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID: "turn-1",
		Attr: llmusage.Attribution{
			OrganizationID: "org-1",
			TurnKind:       llmusage.TurnKindChat,
			PlateKind:      llmusage.PlateThread,
			PlateID:        "thread-1",
			Model:          "model-a",
			CurrencyCode:   llmusage.CurrencyUSD,
		},
		Messages: []llmusage.Message{{
			Iteration: 1, Model: "model-a",
			PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
			CostScaled: 20_000, CurrencyCode: llmusage.CurrencyUSD, FinishReason: "stop",
		}},
		Patch: llmusage.Turn{
			Model: "model-a", StopReason: "DONE", IterationCount: 1,
			PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, CostScaled: 20_000,
			CurrencyCode: llmusage.CurrencyUSD,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if turn.ID != "turn-1" || plate.CostScaled != 0 || plate.UnpricedMessages != 1 || plate.CurrencyCode != "USD" {
		t.Fatalf("turn=%+v plate=%+v", turn, plate)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeTurn_IdempotentDoesNotRebump(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))

	mock.ExpectBegin()
	mock.ExpectQuery("UPDATE orc_llm_usage_turns SET").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT (.+) FROM orc_llm_usage_turns WHERE id").
		WillReturnRows(completedTurnRows("turn-1", 20_000))
	mock.ExpectQuery("FROM orc_llm_usage_plates").
		WillReturnRows(sqlmock.NewRows([]string{
			"organization_id", "plate_kind", "plate_id", "currency_code", "turn_count",
			"prompt_tokens", "completion_tokens", "total_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow("org-1", "thread", "thread-1", "USD", 1, 10, 5, 15, 20_000, int64(1_000_000), int64(0), int64(1_000_000), 0))
	mock.ExpectCommit()

	_, plate, err := r.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID: "turn-1",
		Attr:   llmusage.Attribution{OrganizationID: "org-1", PlateKind: llmusage.PlateThread, PlateID: "thread-1"},
		Patch:  llmusage.Turn{CostScaled: 20_000, TotalTokens: 15},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plate.TurnCount != 1 || plate.CostScaled != 20_000 || plate.CurrencyCode != "USD" {
		t.Fatalf("plate rebound? %+v", plate)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeTurn_LateStartWhenTurnIDEmpty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))

	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO orc_llm_usage_turns").
		WillReturnRows(turnRows("turn-late"))
	mock.ExpectQuery("UPDATE orc_llm_usage_turns SET").
		WillReturnRows(completedTurnRows("turn-late", 10_000))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_plates").WithArgs("turn-late").
		WillReturnRows(sqlmock.NewRows([]string{
			"organization_id", "plate_kind", "plate_id", "currency_code", "turn_count",
			"prompt_tokens", "completion_tokens", "total_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow("org-1", "thread", "thread-1", "USD", 1, 0, 0, 0, 0, int64(1_000_000), int64(0), int64(1_000_000), 0))
	mock.ExpectCommit()

	turn, plate, err := r.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		Attr: llmusage.Attribution{
			OrganizationID: "org-1",
			TurnKind:       llmusage.TurnKindChat,
			PlateKind:      llmusage.PlateThread,
			PlateID:        "thread-1",
		},
		Patch: llmusage.Turn{TotalTokens: 3, CostScaled: 10_000, StopReason: "DONE", IterationCount: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if turn.ID != "turn-late" || plate.CostScaled != 0 {
		t.Fatalf("turn=%+v plate=%+v", turn, plate)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStartTurn_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_turns").
		WillReturnError(errors.New("db down"))
	_, err = r.StartTurn(context.Background(), llmusage.Attribution{OrganizationID: "org-1", TurnKind: "chat"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStartTurn_RetriesWithoutProjectOnFK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_turns").
		WillReturnError(errors.New("pq: insert or update on table \"orc_llm_usage_turns\" violates foreign key constraint (SQLSTATE 23503)"))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_turns").
		WillReturnRows(turnRows("turn-1"))
	got, err := r.StartTurn(context.Background(), llmusage.Attribution{
		OrganizationID: "org-1",
		ProjectID:      "missing-project",
		TurnKind:       llmusage.TurnKindChat,
		PlateKind:      llmusage.PlateThread,
		PlateID:        "thread-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "turn-1" {
		t.Fatalf("id = %q", got.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeTurn_SkipsPlateWithoutOrg(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	now := time.Now().UTC()
	mock.ExpectBegin()
	mock.ExpectQuery("UPDATE orc_llm_usage_turns SET").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "project_id", "account_id", "turn_kind", "plate_kind", "plate_id", "job_id",
			"model", "stop_reason", "iteration_count", "prompt_tokens", "completion_tokens", "total_tokens",
			"cache_read_tokens", "cache_creation_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "currency_code", "credential_source",
			"started_at", "completed_at", "created_at", "updated_at",
		}).AddRow(
			"turn-1", nil, nil, nil, "naokifile", "job", "job-1", nil,
			"model-a", "DONE", 1, 0, 0, 3,
			0, 0, int64(10_000), int64(1_000_000), int64(0), int64(1_000_000), "USD", "platform", now, now, now, now,
		))
	mock.ExpectCommit()

	_, plate, err := r.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID: "turn-1",
		Attr:   llmusage.Attribution{TurnKind: llmusage.TurnKindNaokifile, PlateKind: llmusage.PlateJob, PlateID: "job-1"},
		Patch:  llmusage.Turn{TotalTokens: 3, CostScaled: 10_000, StopReason: "DONE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plate.CostScaled != 0 {
		t.Fatalf("unattributed plate bump: %+v", plate)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeTurn_RejectsNonPositiveIteration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectBegin()
	mock.ExpectRollback()
	_, _, err = r.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID:   "turn-1",
		Messages: []llmusage.Message{{Iteration: 0, CostScaled: 1}},
	})
	if err == nil {
		t.Fatal("expected iteration error")
	}
}

func TestSumOrganization_CompletedTurnsInPeriod(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	from := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("FROM orc_llm_usage_turns").
		WithArgs("org-1", "USD", from, to).
		WillReturnRows(sqlmock.NewRows([]string{
			"count", "prompt_tokens", "completion_tokens", "total_tokens",
			"cost_scaled", "cost_scale_factor", "credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow(4, 100, 50, 150, int64(80_000), int64(1_000_000), int64(800_000), int64(1_000_000), 2))

	got, err := r.SumOrganization(context.Background(), "org-1", "usd", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if got.TurnCount != 4 || got.CostScaled != 80_000 || got.CreditsScaled != 800_000 || got.CurrencyCode != "USD" || got.TotalTokens != 150 || got.UnpricedMessages != 2 {
		t.Fatalf("got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSumOrganization_EmptyOrg(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	got, err := r.SumOrganization(context.Background(), "", "USD", time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got.TurnCount != 0 || got.CostScaled != 0 {
		t.Fatalf("got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSumPlate_UsesMaterializedProjectionPointLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("FROM orc_llm_usage_plates").
		WithArgs("org-1", "thread", "thread-1", "USD").
		WillReturnRows(sqlmock.NewRows([]string{
			"organization_id", "plate_kind", "plate_id", "currency_code", "turn_count",
			"prompt_tokens", "completion_tokens", "total_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow("org-1", "thread", "thread-1", "USD", 9, 100, 50, 150, int64(80_000), int64(1_000_000), int64(0), int64(1_000_000), 2))

	got, err := r.SumPlate(context.Background(), "org-1", "thread", "thread-1", "usd")
	if err != nil {
		t.Fatal(err)
	}
	if got.TurnCount != 9 || got.CostScaled != 80_000 || got.UnpricedMessages != 2 {
		t.Fatalf("got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordMessage_RequiresTurnID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	err = r.RecordMessage(context.Background(), llmusage.Message{Iteration: 1, CostScaled: 1})
	if err == nil {
		t.Fatal("expected turn_id error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordMessage_InsertsIteration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	pricedAt := time.Date(2026, 8, 17, 7, 0, 0, 0, time.UTC)
	mock.ExpectExec("INSERT INTO orc_llm_usage_messages").
		WithArgs("turn-1", "org-1", 1, "model-a", 10, 5, 15, 0, 0, int64(20_000), "USD", "stop", "",
			"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002", "00000000-0000-0000-0000-000000000003",
			&pricedAt, "priced", "", int64(1_000_000), int64(0), int64(1_000_000), "platform").
		WillReturnResult(sqlmock.NewResult(0, 1))
	err = r.RecordMessage(context.Background(), llmusage.Message{
		TurnID: "turn-1", OrganizationID: "org-1", Iteration: 1, Model: "model-a",
		PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
		CostScaled: 20_000, CurrencyCode: llmusage.CurrencyUSD, FinishReason: "stop",
		ModelPricingID: "00000000-0000-0000-0000-000000000001", ConversionID: "00000000-0000-0000-0000-000000000002",
		USDCreditID: "00000000-0000-0000-0000-000000000003", PricedAt: &pricedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListOpenTurns_OldestFirst(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	before := time.Date(2026, 8, 16, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("completed_at IS NULL AND started_at").
		WithArgs(before, 10).
		WillReturnRows(turnRows("turn-open"))
	got, err := r.ListOpenTurns(context.Background(), before, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "turn-open" || got[0].CompletedAt != nil {
		t.Fatalf("got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverOpenTurns_CompletesStaleTurnAndBumpsPlate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	before := time.Date(2026, 8, 16, 0, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("FOR UPDATE SKIP LOCKED").
		WithArgs(before, 10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "organization_id", "plate_kind", "plate_id"}).
			AddRow("turn-open", "org-1", "thread", "thread-1"))
	mock.ExpectQuery("INSERT INTO orc_llm_usage_plates").WithArgs("turn-open").
		WillReturnRows(sqlmock.NewRows([]string{
			"organization_id", "plate_kind", "plate_id", "currency_code", "turn_count",
			"prompt_tokens", "completion_tokens", "total_tokens", "cost_scaled", "cost_scale_factor",
			"credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow("org-1", "thread", "thread-1", "USD", 1, 10, 5, 15, int64(20_000), int64(1_000_000), int64(0), int64(1_000_000), 0))
	mock.ExpectCommit()

	got, err := r.RecoverOpenTurns(context.Background(), before, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Fatalf("recovered=%d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverOpenTurns_SkipsPlateWithoutOrg(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	before := time.Date(2026, 8, 16, 0, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("FOR UPDATE SKIP LOCKED").
		WithArgs(before, 10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "organization_id", "plate_kind", "plate_id"}).
			AddRow("turn-open", nil, "thread", "thread-1"))
	mock.ExpectCommit()

	got, err := r.RecoverOpenTurns(context.Background(), before, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Fatalf("recovered=%d", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSumOrganization_TokenSumsStayBigint(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	overflow := int64(3_000_000_000)
	mock.ExpectQuery("FROM orc_llm_usage_turns").
		WithArgs("org-1", "USD", nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{
			"count", "prompt_tokens", "completion_tokens", "total_tokens",
			"cost_scaled", "cost_scale_factor", "credits_scaled", "credits_scale_factor", "unpriced_messages",
		}).AddRow(int64(2), overflow, overflow, overflow, int64(1), int64(1_000_000), int64(10), int64(1_000_000), int64(0)))

	got, err := r.SumOrganization(context.Background(), "org-1", "USD", time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got.PromptTokens != overflow || got.TurnCount != 2 {
		t.Fatalf("got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
