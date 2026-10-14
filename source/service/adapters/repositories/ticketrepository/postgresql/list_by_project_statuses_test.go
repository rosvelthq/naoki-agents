package postgresql_test

import (
	"context"
	"database/sql/driver"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/service/core/domain/ticket"
)

func ticketColumns() []string {
	return []string{
		"id", "organization_id", "ticket_tracker_id", "kind", "status", "substatus", "name", "description", "priority",
		"confidence", "effort",
		"creator_account_id", "agent_id", "due_date", "purpose", "agentic",
		"active_value_target", "active_run_mode",
		"origin_thread_id", "origin_position",
		"created_at", "updated_at",
	}
}

func ticketRow(id, orgID, trackerID, status string, createdAt time.Time) []driver.Value {
	return []driver.Value{
		id, orgID, trackerID, "STANDARD", status, "", "name-" + id, "desc", 0,
		nil, nil,
		nil, nil, nil, "IMPLEMENTATION", nil,
		"development", "run",
		nil, nil,
		createdAt, createdAt,
	}
}

func TestListByProjectAndStatuses_ReturnsTicketsAcrossTrackers(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	now := time.Date(2026, 6, 6, 12, 0, 0, 0, time.UTC)
	statuses := []ticket.Status{ticket.StatusInProgress, ticket.StatusInReview}

	mock.ExpectQuery(`SELECT t\.id.+FROM tkt_tickets t.+JOIN tkt_trackers tr`).
		WithArgs(testOrgID, "proj-1", anyArg{}).
		WillReturnRows(sqlmock.NewRows(ticketColumns()).
			AddRow(ticketRow("t-1", "org-1", "trk-a", "IN_PROGRESS", now)...).
			AddRow(ticketRow("t-2", "org-1", "trk-b", "IN_REVIEW", now)...))

	got, err := r.ListByProjectAndStatuses(context.Background(), "proj-1", statuses)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 tickets, got %d", len(got))
	}
	if got[0].ID != "t-1" || got[0].TicketTrackerID != "trk-a" {
		t.Fatalf("unexpected first ticket: %+v", got[0])
	}
	if got[1].ID != "t-2" || got[1].TicketTrackerID != "trk-b" {
		t.Fatalf("unexpected second ticket: %+v", got[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListByProjectAndStatuses_ExcludesOtherProjects(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery(`SELECT t\.id.+FROM tkt_tickets t.+JOIN tkt_trackers tr`).
		WithArgs(testOrgID, "proj-1", anyArg{}).
		WillReturnRows(sqlmock.NewRows(ticketColumns()))

	got, err := r.ListByProjectAndStatuses(context.Background(), "proj-1", []ticket.Status{ticket.StatusInProgress})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no tickets, got %d", len(got))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListByProjectAndStatuses_PassesStatusFilter(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	now := time.Date(2026, 6, 6, 12, 0, 0, 0, time.UTC)
	statuses := []ticket.Status{ticket.StatusInProgress}

	mock.ExpectQuery(`SELECT t\.id.+FROM tkt_tickets t.+JOIN tkt_trackers tr`).
		WithArgs(testOrgID, "proj-1", anyArg{}).
		WillReturnRows(sqlmock.NewRows(ticketColumns()).
			AddRow(ticketRow("t-1", "org-1", "trk-a", "IN_PROGRESS", now)...))

	got, err := r.ListByProjectAndStatuses(context.Background(), "proj-1", statuses)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 ticket, got %d", len(got))
	}
	if got[0].Status != ticket.StatusInProgress {
		t.Fatalf("unexpected status: %s", got[0].Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
