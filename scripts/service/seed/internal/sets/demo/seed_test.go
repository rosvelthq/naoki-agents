package demo

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// TestSeedAgent_Idempotent exercises the simplest all-SQL seeder — the agent
// row — to confirm the ON CONFLICT DO NOTHING path is wired. The other
// seeders follow the same pattern (SELECT → INSERT or UPSERT) so one focused
// test keeps the suite honest without duplicating sqlmock plumbing across
// every step.
func TestSeedAgent_Idempotent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}

	mock.ExpectExec(`INSERT INTO tkt_agents`).
		WithArgs(FullstackAgentID, FullstackAgentName, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tkt_agents`).
		WithArgs(FullstackAgentID, FullstackAgentName, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := seedAgent(context.Background(), deps); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := seedAgent(context.Background(), deps); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
