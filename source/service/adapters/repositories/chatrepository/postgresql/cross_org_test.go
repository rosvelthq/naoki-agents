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

const (
	orgA = "org-a"
	orgB = "org-b"
)

func newRepoForOrg(t *testing.T, orgID string) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewRepository(pgclient.New(db), currentorganization.New(orgID)), mock, func() { _ = db.Close() }
}

func TestGetConversation_SameIDDifferentOrgs(t *testing.T) {
	const convID = "conv-shared"
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.UTC)

	repoA, mockA, closeA := newRepoForOrg(t, orgA)
	defer closeA()
	mockA.ExpectQuery("FROM cht_conversations").
		WithArgs(orgA, convID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "title", "created_by", "created_at", "updated_at",
			"archived_at", "current_send_id", "current_send_account_id", "current_send_started_at",
		}).AddRow(convID, orgA, "osaka chat", "acct-a", now, now, nil, nil, nil, nil))

	convA, err := repoA.GetConversation(context.Background(), convID)
	if err != nil {
		t.Fatalf("org A: %v", err)
	}
	if convA.OrganizationID != orgA {
		t.Fatalf("org A conv = %+v", convA)
	}

	repoB, mockB, closeB := newRepoForOrg(t, orgB)
	defer closeB()
	mockB.ExpectQuery("FROM cht_conversations").
		WithArgs(orgB, convID).
		WillReturnError(sql.ErrNoRows)

	_, err = repoB.GetConversation(context.Background(), convID)
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("org B err = %v, want ErrNotFound", err)
	}
}

func TestReleaseSendLease_JoinsMessagesByOrganization(t *testing.T) {
	const convID = "conv-shared"

	repoA, mockA, closeA := newRepoForOrg(t, orgA)
	defer closeA()

	mockA.ExpectBegin()
	mockA.ExpectExec(`UPDATE cht_messages[\s\S]+c\.organization_id = m\.organization_id[\s\S]+c\.id = m\.conversation_id`).
		WithArgs(convID, orgA, "lease-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mockA.ExpectExec("UPDATE cht_conversations").
		WithArgs(convID, orgA, "lease-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mockA.ExpectCommit()

	if err := repoA.ReleaseSendLease(context.Background(), convID, "lease-1", true); err != nil {
		t.Fatalf("ReleaseSendLease: %v", err)
	}
	if err := mockA.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
