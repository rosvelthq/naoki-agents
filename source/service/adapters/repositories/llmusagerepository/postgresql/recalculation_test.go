package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestAppendMessageCalculationAppendsCalculationAndMarksPriced(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	pricedAt := time.Date(2026, 8, 17, 13, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM orc_llm_usage_messages message").WithArgs("message-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "turn_id", "pricing_status", "organization_id", "plate_kind", "plate_id", "currency_code", "completed",
		}).AddRow("message-1", "turn-1", "priced", "org-1", "thread", "thread-1", "USD", true))
	mock.ExpectQuery("FROM orc_llm_usage_message_calculations").WithArgs("message-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"computed_usd_cost_scaled", "computed_cost_scale_factor",
			"computed_credits_scaled", "computed_credits_scale_factor", "currency",
		}).AddRow(int64(3), int64(1_000_000), int64(1), int64(1_000_000), "USD"))
	mock.ExpectExec("INSERT INTO orc_llm_usage_message_calculations").
		WithArgs("message-1", "price-2", "fx-2", "credit-2", "USD", int64(8), int64(1_000_000), int64(80), int64(1_000_000), pricedAt, llmusage.CalculationReasonCorrection).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_messages").WithArgs("message-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_turns").WithArgs("turn-1", int64(5), int64(79)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_plates").
		WithArgs("org-1", "thread", "thread-1", "USD", int64(5), 0, int64(79)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = r.AppendMessageCalculation(context.Background(), "message-1", appvars.PriceQuote{
		ModelPricingID: "price-2", ConversionID: "fx-2", USDCreditID: "credit-2",
		CostScaled: 8, CostScaleFactor: 1_000_000, CreditsScaled: 80, CreditsScaleFactor: 1_000_000,
		CurrencyCode: "USD", PricedAt: pricedAt,
	}, llmusage.CalculationReasonCorrection)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAppendMessageCalculation_MixedScaleFactorDelta(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	pricedAt := time.Date(2026, 8, 17, 13, 0, 0, 0, time.UTC)
	// prev 2 @ factor 3 → canon 666667; next 4 @ factor 7 → canon 571429; delta -95338
	mock.ExpectBegin()
	mock.ExpectQuery("FROM orc_llm_usage_messages message").WithArgs("message-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "turn_id", "pricing_status", "organization_id", "plate_kind", "plate_id", "currency_code", "completed",
		}).AddRow("message-1", "turn-1", "priced", "org-1", "thread", "thread-1", "USD", true))
	mock.ExpectQuery("FROM orc_llm_usage_message_calculations").WithArgs("message-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"computed_usd_cost_scaled", "computed_cost_scale_factor",
			"computed_credits_scaled", "computed_credits_scale_factor", "currency",
		}).AddRow(int64(2), int64(3), int64(2), int64(3), "USD"))
	mock.ExpectExec("INSERT INTO orc_llm_usage_message_calculations").
		WithArgs("message-1", "price-2", "fx-2", "credit-2", "USD", int64(4), int64(7), int64(4), int64(7), pricedAt, llmusage.CalculationReasonCorrection).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_messages").WithArgs("message-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	deltaCost := llmusage.DeltaCanonicalCost(
		llmusage.Money{Scaled: 4, Factor: 7},
		llmusage.Money{Scaled: 2, Factor: 3},
	)
	deltaCredits := llmusage.DeltaCanonicalCredits(
		llmusage.Money{Scaled: 4, Factor: 7},
		llmusage.Money{Scaled: 2, Factor: 3},
	)
	if deltaCost != 571_429-666_667 || deltaCredits != deltaCost {
		t.Fatalf("deltaCost=%d deltaCredits=%d", deltaCost, deltaCredits)
	}
	mock.ExpectExec("UPDATE orc_llm_usage_turns").WithArgs("turn-1", deltaCost, deltaCredits).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_plates").
		WithArgs("org-1", "thread", "thread-1", "USD", deltaCost, 0, deltaCredits).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = r.AppendMessageCalculation(context.Background(), "message-1", appvars.PriceQuote{
		ModelPricingID: "price-2", ConversionID: "fx-2", USDCreditID: "credit-2",
		CostScaled: 4, CostScaleFactor: 7, CreditsScaled: 4, CreditsScaleFactor: 7,
		CurrencyCode: "USD", PricedAt: pricedAt,
	}, llmusage.CalculationReasonCorrection)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAppendMessageCalculationPricesUnpricedMessageWithOneDelta(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	pricedAt := time.Date(2026, 8, 17, 5, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM orc_llm_usage_messages message").WithArgs("message-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "turn_id", "pricing_status", "organization_id", "plate_kind", "plate_id", "currency_code", "completed",
		}).AddRow("message-1", "turn-1", "unpriced", "org-1", "thread", "thread-1", "USD", true))
	mock.ExpectQuery("FROM orc_llm_usage_message_calculations").WithArgs("message-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO orc_llm_usage_message_calculations").
		WithArgs("message-1", "price-1", "fx-1", "credit-1", "USD", int64(8), int64(1_000_000), int64(800), int64(1_000_000), pricedAt, llmusage.CalculationReasonManual).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_messages").WithArgs("message-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_turns").WithArgs("turn-1", int64(8), int64(800)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orc_llm_usage_plates").
		WithArgs("org-1", "thread", "thread-1", "USD", int64(8), 1, int64(800)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = r.AppendMessageCalculation(context.Background(), "message-1", appvars.PriceQuote{
		ModelPricingID: "price-1", ConversionID: "fx-1", USDCreditID: "credit-1",
		CostScaled: 8, CostScaleFactor: 1_000_000, CreditsScaled: 800, CreditsScaleFactor: 1_000_000,
		CurrencyCode: "USD", PricedAt: pricedAt,
	}, llmusage.CalculationReasonManual)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
