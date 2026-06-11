package demo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/scripts/service-seed/internal/wiring"
)

func TestSeedAgent_Idempotent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}

	mock.ExpectExec(`INSERT INTO org_agents`).
		WithArgs(FullstackAgentID, "org-1", FullstackAgentName, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO org_agents`).
		WithArgs(FullstackAgentID, "org-1", FullstackAgentName, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := seedAgent(context.Background(), deps, "org-1"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := seedAgent(context.Background(), deps, "org-1"); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
