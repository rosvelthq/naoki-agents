package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/chat"
	pgclient "naokiagents/service/infrastructure/postgresql"
)

const testOrgID = "test-org-id"

func newMockRepo(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewRepository(pgclient.New(db), currentorganization.New(testOrgID)), mock, func() { _ = db.Close() }
}

func TestCreateConversationWithOwner_ReturnsGeneratedFields(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	now := time.Date(2026, 6, 23, 12, 0, 0, 0, time.UTC)
	title := "Assistant"
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO cht_conversations").
		WithArgs(testOrgID, title, "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "title", "created_by", "created_at", "updated_at",
			"archived_at", "current_send_id", "current_send_account_id", "current_send_started_at",
		}).AddRow("conv-1", testOrgID, title, "acct-1", now, now, nil, nil, nil, nil))
	mock.ExpectExec("INSERT INTO cht_conversation_members").
		WithArgs(testOrgID, "conv-1", "acct-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	conv, err := repo.CreateConversationWithOwner(context.Background(), chat.Conversation{
		OrganizationID: testOrgID,
		Title:          &title,
	}, "acct-1")
	if err != nil {
		t.Fatalf("CreateConversationWithOwner: %v", err)
	}
	if conv.ID != "conv-1" || conv.CreatedBy != "acct-1" || conv.Title == nil || *conv.Title != title {
		t.Fatalf("unexpected conversation: %+v", conv)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateConversationWithOwner_RollsBackOnMemberInsertFailure(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	now := time.Date(2026, 6, 23, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO cht_conversations").
		WithArgs(testOrgID, nil, "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "title", "created_by", "created_at", "updated_at",
			"archived_at", "current_send_id", "current_send_account_id", "current_send_started_at",
		}).AddRow("conv-1", testOrgID, nil, "acct-1", now, now, nil, nil, nil, nil))
	mock.ExpectExec("INSERT INTO cht_conversation_members").
		WithArgs(testOrgID, "conv-1", "acct-1").
		WillReturnError(errors.New("member insert failed"))
	mock.ExpectRollback()

	_, err := repo.CreateConversationWithOwner(context.Background(), chat.Conversation{OrganizationID: testOrgID}, "acct-1")
	if err == nil {
		t.Fatal("expected error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetConversation_CrossOrgReturnsNotFound(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectQuery("FROM cht_conversations").
		WithArgs(testOrgID, "conv-1").
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetConversation(context.Background(), "conv-1")
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAppendMessage_ReturnsGeneratedIDPositionAndTimestamp(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	now := time.Date(2026, 6, 23, 12, 0, 0, 0, time.UTC)
	accountID := "acct-1"
	content := []byte(`{"text":"hi"}`)
	mock.ExpectQuery("INSERT INTO cht_messages").
		WithArgs(testOrgID, "conv-1", chat.RoleUser, accountID, content, false).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "conversation_id", "position", "role", "account_id", "content", "created_at", "interrupted",
		}).AddRow("msg-1", testOrgID, "conv-1", int64(1), chat.RoleUser, accountID, content, now, false))

	msg, err := repo.AppendMessage(context.Background(), chat.Message{
		ConversationID: "conv-1",
		Role:           chat.RoleUser,
		AccountID:      &accountID,
		Content:        content,
	})
	if err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if msg.ID != "msg-1" || msg.Position != 1 || !msg.CreatedAt.Equal(now) {
		t.Fatalf("unexpected message: %+v", msg)
	}
	if string(msg.Content) != string(content) {
		t.Fatalf("content = %s", msg.Content)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireSendLease_FreshConversation_Acquires(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT current_send_id, current_send_started_at").
		WithArgs("conv-1", testOrgID, "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{"current_send_id", "current_send_started_at"}).AddRow(nil, nil))
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "acct-1", "lease-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-1", "lease-1", 10*time.Minute)
	if err != nil {
		t.Fatalf("AcquireSendLease: %v", err)
	}
	if got != chat.LeaseAcquired {
		t.Fatalf("result = %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireSendLease_BusyConversation_ReturnsBusy(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT current_send_id, current_send_started_at").
		WithArgs("conv-1", testOrgID, "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{"current_send_id", "current_send_started_at"}).
			AddRow("lease-active", time.Now()))
	mock.ExpectRollback()

	got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-1", "lease-1", 10*time.Minute)
	if err != nil {
		t.Fatalf("AcquireSendLease: %v", err)
	}
	if got != chat.LeaseBusy {
		t.Fatalf("result = %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireSendLease_ExpiredLease_Acquires(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT current_send_id, current_send_started_at").
		WithArgs("conv-1", testOrgID, "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{"current_send_id", "current_send_started_at"}).
			AddRow("lease-old", time.Now().Add(-11*time.Minute)))
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "acct-1", "lease-2").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-1", "lease-2", 10*time.Minute)
	if err != nil {
		t.Fatalf("AcquireSendLease: %v", err)
	}
	if got != chat.LeaseAcquired {
		t.Fatalf("result = %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireSendLease_CrossOrg_ReturnsNotFound(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT current_send_id, current_send_started_at").
		WithArgs("conv-1", testOrgID, "acct-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-1", "lease-1", 10*time.Minute)
	if err != nil {
		t.Fatalf("AcquireSendLease: %v", err)
	}
	if got != chat.LeaseNotFound {
		t.Fatalf("result = %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSendLease_GuardedByLeaseID(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "wrong-lease").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	if err := repo.ReleaseSendLease(context.Background(), "conv-1", "wrong-lease", false); err != nil {
		t.Fatalf("ReleaseSendLease: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSendLease_MarksLastAssistantInterrupted_WhenGuardMatches(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE cht_messages").
		WithArgs("conv-1", testOrgID, "lease-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "lease-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repo.ReleaseSendLease(context.Background(), "conv-1", "lease-1", true); err != nil {
		t.Fatalf("ReleaseSendLease: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSendLease_DoesNotMarkInterrupted_WhenGuardMisses(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE cht_messages").
		WithArgs("conv-1", testOrgID, "old-lease").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "old-lease").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	if err := repo.ReleaseSendLease(context.Background(), "conv-1", "old-lease", true); err != nil {
		t.Fatalf("ReleaseSendLease: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireSendLease_NotCreator_ReturnsNotFound(t *testing.T) {
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	// SELECT scopes by organization_id AND created_by = accountID; a different
	// account sees no rows, exactly like a cross-org attempt.
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT current_send_id, current_send_started_at").
		WithArgs("conv-1", testOrgID, "acct-other").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-other", "lease-1", 10*time.Minute)
	if err != nil {
		t.Fatalf("AcquireSendLease: %v", err)
	}
	if got != chat.LeaseNotFound {
		t.Fatalf("result = %q, want LeaseNotFound", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseSendLease_AfterExpiryReassigned_IsNoop(t *testing.T) {
	// After a lease expires and another sender acquires a new one, releasing
	// the old lease ID must not clear the new sender's lease (WHERE guard by lease ID
	// results in 0 rows affected — a no-op with no error).
	repo, mock, closeFn := newMockRepo(t)
	defer closeFn()

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE cht_conversations").
		WithArgs("conv-1", testOrgID, "old-expired-lease").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	if err := repo.ReleaseSendLease(context.Background(), "conv-1", "old-expired-lease", false); err != nil {
		t.Fatalf("ReleaseSendLease: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
