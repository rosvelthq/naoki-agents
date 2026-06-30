package workbench

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/scripts/service-seed/internal/wiring"
)

func ticketByName(mock sqlmock.Sqlmock, trackerID, name string, id string) {
	rows := sqlmock.NewRows([]string{"id"})
	if id != "" {
		rows.AddRow(id)
	}
	mock.ExpectQuery(`SELECT id FROM tkt_tickets WHERE ticket_tracker_id`).
		WithArgs(trackerID, name).
		WillReturnRows(rows)
}

func expectClearTicketAgent(mock sqlmock.Sqlmock, ticketID string) {
	mock.ExpectExec(`DELETE FROM tkt_ticket_agents WHERE ticket_id = \$1`).
		WithArgs(ticketID).
		WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestEnsureTicket_insertsWhenMissing(t *testing.T) {
	t.Parallel()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}
	ticket := Ticket{
		Name:        "Berlin Hours Logger README",
		Description: "desc",
		Status:      "TO_DO",
		Priority:    1,
	}

	ticketByName(mock, "tracker-1", ticket.Name, "")
	mock.ExpectQuery(`INSERT INTO tkt_tickets`).
		WithArgs("org-1", "tracker-1", ticket.Status, ticket.Substatus, ticket.Name, ticket.Description, ticket.Priority, "acct-1", nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ticket-new"))
	expectClearTicketAgent(mock, "ticket-new")

	if _, err := ensureTicket(context.Background(), deps, "org-1", "tracker-1", "acct-1", ticket); err != nil {
		t.Fatalf("ensureTicket: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestEnsureTicket_renamesViaPriorTitle(t *testing.T) {
	const currentName = "ensureTicket rename current"
	const priorName = "ensureTicket rename prior"
	ticketPriorTitles[currentName] = priorName
	t.Cleanup(func() { delete(ticketPriorTitles, currentName) })

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}
	ticket := Ticket{
		Name:        currentName,
		Description: "desc",
		Status:      "BACKLOG",
		Priority:    3,
	}

	ticketByName(mock, "tracker-1", ticket.Name, "")
	ticketByName(mock, "tracker-1", ticket.Name, "")
	ticketByName(mock, "tracker-1", priorName, "ticket-old")
	mock.ExpectExec(`UPDATE tkt_tickets`).
		WithArgs("ticket-old", ticket.Name, ticket.Status, ticket.Substatus, ticket.Description, ticket.Priority, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectClearTicketAgent(mock, "ticket-old")

	if id, err := ensureTicket(context.Background(), deps, "org-1", "tracker-1", "acct-1", ticket); err != nil {
		t.Fatalf("ensureTicket: %v", err)
	} else if id != "ticket-old" {
		t.Fatalf("id = %q, want ticket-old", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestEnsureTicket_dropsStalePriorDuplicate(t *testing.T) {
	const currentName = "ensureTicket stale current"
	const priorName = "ensureTicket stale prior"
	ticketPriorTitles[currentName] = priorName
	t.Cleanup(func() { delete(ticketPriorTitles, currentName) })

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}
	ticket := Ticket{
		Name:        currentName,
		Description: "desc",
		Status:      "BACKLOG",
		Priority:    3,
	}

	ticketByName(mock, "tracker-1", ticket.Name, "ticket-new")
	ticketByName(mock, "tracker-1", priorName, "ticket-old")
	mock.ExpectExec(`DELETE FROM tkt_tickets WHERE id = \$1`).
		WithArgs("ticket-old").
		WillReturnResult(sqlmock.NewResult(0, 1))
	ticketByName(mock, "tracker-1", ticket.Name, "ticket-new")
	mock.ExpectExec(`UPDATE tkt_tickets`).
		WithArgs("ticket-new", ticket.Name, ticket.Status, ticket.Substatus, ticket.Description, ticket.Priority, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectClearTicketAgent(mock, "ticket-new")

	if id, err := ensureTicket(context.Background(), deps, "org-1", "tracker-1", "acct-1", ticket); err != nil {
		t.Fatalf("ensureTicket: %v", err)
	} else if id != "ticket-new" {
		t.Fatalf("id = %q, want ticket-new", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestDropStalePriorTicket_noOpWithoutCurrentRow(t *testing.T) {
	t.Parallel()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	deps := &wiring.Deps{DB: db}
	ticketByName(mock, "tracker-1", "current", "")

	if err := dropStalePriorTicket(context.Background(), deps, "tracker-1", "current", "prior"); err != nil {
		t.Fatalf("dropStalePriorTicket: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
