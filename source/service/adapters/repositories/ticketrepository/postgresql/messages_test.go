package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/ticket"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCreateMessage_PersistsParentAndAgent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID))
	parentID := "parent-1"
	agentID := "agent-1"
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`INSERT INTO tkt_messages`).
		WithArgs(testOrgID, "th-1", parentID, nil, agentID, "AGENT", "hello from agent", nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("msg-1", now))

	id, createdAt, err := r.CreateMessage(context.Background(), ticket.Message{
		ThreadID:        "th-1",
		ParentMessageID: &parentID,
		AgentID:         &agentID,
		Author:          ticket.AuthorAgent,
		Message:         "hello from agent",
	})
	if err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if id != "msg-1" {
		t.Fatalf("id = %q", id)
	}
	if !createdAt.Equal(now) {
		t.Fatalf("createdAt = %v", createdAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet: %v", err)
	}
}

func TestListMessages_ReadsParentAndAgent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID))
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	parentID := "parent-1"
	agentID := "agent-1"

	mock.ExpectQuery(`SELECT id, organization_id, ticket_thread_id, parent_message_id`).
		WithArgs(testOrgID, "th-1", 0, 20).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_thread_id", "parent_message_id", "account_id", "agent_id",
			"author", "message", "created_at", "total",
		}).AddRow("msg-1", testOrgID, "th-1", parentID, nil, agentID, "AGENT", "hi", now, 1))

	items, total, err := r.ListMessages(context.Background(), "th-1", 0, 20)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("total=%d len=%d", total, len(items))
	}
	got := items[0]
	if got.ParentMessageID == nil || *got.ParentMessageID != parentID {
		t.Fatalf("ParentMessageID = %v", got.ParentMessageID)
	}
	if got.AgentID == nil || *got.AgentID != agentID {
		t.Fatalf("AgentID = %v", got.AgentID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet: %v", err)
	}
}

func TestGetMessageByID_Found(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID))
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`SELECT id, organization_id, ticket_thread_id, parent_message_id`).
		WithArgs(testOrgID, "msg-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_thread_id", "parent_message_id", "account_id", "agent_id",
			"author", "message", "created_at",
		}).AddRow("msg-1", testOrgID, "th-1", nil, "acc-1", nil, "USER", "hi", now))

	got, err := r.GetMessageByID(context.Background(), "msg-1")
	if err != nil {
		t.Fatalf("GetMessageByID: %v", err)
	}
	if got == nil || got.ID != "msg-1" || got.AccountID == nil || *got.AccountID != "acc-1" {
		t.Fatalf("got = %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet: %v", err)
	}
}
