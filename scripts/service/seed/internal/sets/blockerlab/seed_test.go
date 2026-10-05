package blockerlab

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"naokiagents/scripts/service-seed/internal/wiring"
)

func TestApplyTextualReference_StagesTodoBoardAndEnqueuesEval(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}

	mock.ExpectQuery(`SELECT id FROM org_organizations`).
		WithArgs(orgAlajuela).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("org-alj"))

	mock.ExpectExec(`INSERT INTO org_agents`).
		WithArgs(fullstackAgentID, "org-alj", "Naoki Fullstack", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT p.id`).
		WithArgs(orgAlajuela, projectKanbanBoard).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("proj-kbn"))

	mock.ExpectQuery(`SELECT t.id`).
		WithArgs(projectKanbanBoard, ticketAuthDesignName).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ticket-design"))

	mock.ExpectQuery(`SELECT t.id`).
		WithArgs(projectKanbanBoard, ticketAuthRateName).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ticket-rate"))

	mock.ExpectExec(`DELETE FROM tkt_relations`).
		WithArgs("ticket-rate", "ticket-design").
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectExec(`UPDATE tkt_tickets SET status`).
		WithArgs("ticket-design", statusToDo).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE tkt_tickets SET status`).
		WithArgs("ticket-rate", statusToDo).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tkt_ticket_agents`).
		WithArgs("org-alj", "ticket-rate", fullstackAgentID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO orc_jobs`).
		WithArgs("org-alj", sqlmock.AnyArg(), "org:org-alj:ticket:ticket-rate:tickets_evaluation", "org:org-alj:project:proj-kbn", "{ticket:ticket-rate,project:proj-kbn}").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := applyTextualReference(context.Background(), deps); err != nil {
		t.Fatalf("applyTextualReference: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestApplyTextualReference_IdempotentReRun(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}
	for run := 0; run < 2; run++ {
		mock.ExpectQuery(`SELECT id FROM org_organizations`).
			WithArgs(orgAlajuela).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("org-alj"))
		mock.ExpectExec(`INSERT INTO org_agents`).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`SELECT p.id`).
			WithArgs(orgAlajuela, projectKanbanBoard).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("proj-kbn"))
		mock.ExpectQuery(`SELECT t.id`).
			WithArgs(projectKanbanBoard, ticketAuthDesignName).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ticket-design"))
		mock.ExpectQuery(`SELECT t.id`).
			WithArgs(projectKanbanBoard, ticketAuthRateName).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ticket-rate"))
		mock.ExpectExec(`DELETE FROM tkt_relations`).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE tkt_tickets SET status`).
			WithArgs("ticket-design", statusToDo).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE tkt_tickets SET status`).
			WithArgs("ticket-rate", statusToDo).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO tkt_ticket_agents`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO orc_jobs`).
			WillReturnResult(sqlmock.NewResult(0, 0))
		if err := applyTextualReference(context.Background(), deps); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
