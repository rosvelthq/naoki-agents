package postgresql

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/service/core/domain/llmusage"
)

func TestInsertMessageUsesTurnCurrencyWhenMessageCurrencyIsEmpty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectExec("INSERT INTO orc_llm_usage_messages").WithArgs(
		"turn-1", "", 1, "model", 10, 5, 15, 0, 0, int64(0), "CNY",
		"", "", "", "", "", nil, "unpriced", "catalog_miss", int64(1_000_000), int64(0), int64(1_000_000), "platform",
	).WillReturnResult(sqlmock.NewResult(0, 1))

	err = insertMessage(context.Background(), db, "turn-1", "", llmusage.Message{
		Iteration: 1, Model: "model",
		PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
		PricingStatus: llmusage.PricingStatusUnpriced,
		PricingError:  llmusage.PricingErrorCatalogMiss,
	}, "cny")
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
