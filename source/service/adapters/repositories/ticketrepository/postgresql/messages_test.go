package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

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

	// No tool_calls → single insert on Conn (no BeginTx).
	mock.ExpectQuery(`INSERT INTO thr_messages`).
		WithArgs(testOrgID, "th-1", parentID, nil, agentID, "AGENT", "hello from agent", "assistant", nil, nil, nil, "LOOP", nil, false, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("msg-1", now))

	id, createdAt, err := r.CreateMessage(context.Background(), ticket.Message{
		ThreadID:        "th-1",
		ParentMessageID: &parentID,
		AgentID:         &agentID,
		Author:          ticket.AuthorAgent,
		Kind:            ticket.MessageKindAssistant,
		Message:         "hello from agent",
		Significance:    ticket.SignificanceLoop,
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

func TestCreateMessage_WithToolCalls_UsesLocalTx(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID))
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO thr_messages`).
		WithArgs(testOrgID, "th-1", nil, nil, nil, "AGENT", "", "assistant", nil, nil, nil, "TURN", nil, false, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("msg-2", now))
	mock.ExpectExec(`INSERT INTO thr_message_tool_calls`).
		WithArgs(testOrgID, "msg-2", "c1", "naoki_get_ticket", `{"ticket_id":"t"}`, "naoki_get_ticket", 0, "").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	id, _, err := r.CreateMessage(context.Background(), ticket.Message{
		ThreadID: "th-1",
		Author:   ticket.AuthorAgent,
		Kind:     ticket.MessageKindAssistant,
		Message:  "",
		ToolCalls: []ticket.MessageToolCall{{
			ToolCallID:   "c1",
			Name:         "naoki_get_ticket",
			Arguments:    `{"ticket_id":"t"}`,
			HumanPreview: "naoki_get_ticket",
			Position:     0,
		}},
	})
	if err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if id != "msg-2" {
		t.Fatalf("id = %q", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet: %v", err)
	}
}

func TestCreateMessage_WithToolCalls_SanitizesInvalidUTF8(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID))
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	bad := string([]byte{0xc3, 0xe2})
	sanitized := "\uFFFD"

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO thr_messages`).
		WithArgs(testOrgID, "th-1", nil, nil, nil, "AGENT", "", "assistant", nil, nil, nil, "TURN", nil, false, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("msg-utf8", now))
	mock.ExpectExec(`INSERT INTO thr_message_tool_calls`).
		WithArgs(testOrgID, "msg-utf8", "c1", "shell_run", `{"cmd":"`+sanitized+`"}`, sanitized, 0, sanitized).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	id, _, err := r.CreateMessage(context.Background(), ticket.Message{
		ThreadID: "th-1",
		Author:   ticket.AuthorAgent,
		Kind:     ticket.MessageKindAssistant,
		Message:  "",
		ToolCalls: []ticket.MessageToolCall{{
			ToolCallID:       "c1",
			Name:             "shell_run",
			Arguments:        `{"cmd":"` + bad + `"}`,
			HumanPreview:     bad,
			Position:         0,
			ThoughtSignature: bad,
		}},
	})
	if err != nil {
		t.Fatalf("CreateMessage: %v", err)
	}
	if id != "msg-utf8" {
		t.Fatalf("id = %q", id)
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

	mock.ExpectQuery(`SELECT id, organization_id, thread_id, parent_message_id`).
		WithArgs(testOrgID, "th-1", 0, 20).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "thread_id", "parent_message_id", "account_id", "agent_id",
			"author", "message", "kind", "llm_content", "tool_call_id", "tool_name", "significance", "created_at", "published_at", "total",
		}).AddRow("msg-1", testOrgID, "th-1", parentID, nil, agentID, "AGENT", "hi", "assistant", nil, nil, nil, "LOOP", now, now, 1))
	mock.ExpectQuery(`SELECT message_id, tool_call_id, name, arguments, human_preview, position, thought_signature`).
		WithArgs(testOrgID, pq.Array([]string{"msg-1"})).
		WillReturnRows(sqlmock.NewRows([]string{
			"message_id", "tool_call_id", "name", "arguments", "human_preview", "position", "thought_signature",
		}))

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

	mock.ExpectQuery(`SELECT id, organization_id, thread_id, parent_message_id`).
		WithArgs(testOrgID, "msg-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "thread_id", "parent_message_id", "account_id", "agent_id",
			"author", "message", "kind", "llm_content", "tool_call_id", "tool_name", "significance", "created_at", "published_at",
		}).AddRow("msg-1", testOrgID, "th-1", nil, "acc-1", nil, "USER", "hi", "prose", nil, nil, nil, "TURN", now, now))
	mock.ExpectQuery(`SELECT message_id, tool_call_id, name, arguments, human_preview, position, thought_signature`).
		WithArgs(testOrgID, pq.Array([]string{"msg-1"})).
		WillReturnRows(sqlmock.NewRows([]string{
			"message_id", "tool_call_id", "name", "arguments", "human_preview", "position", "thought_signature",
		}))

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
