package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/invitetokenrepository/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/invite"
	pg "naokiagents/service/infrastructure/postgresql"
)

const (
	orgA = "org-a"
	orgB = "org-b"
)

func setupOrg(t *testing.T, orgID string) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db), currentorganization.New(orgID)), mock, func() { db.Close() }
}

func TestGetByToken_ScopedToCurrentOrganization(t *testing.T) {
	const token = "invite-token"
	tokenHash := invite.HashToken(token)

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	exp := time.Now().Add(24 * time.Hour)
	mockA.ExpectQuery("FROM invite_tokens").
		WithArgs(orgA, tokenHash).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "email", "role_id", "accepted_by", "expires_at", "used",
		}).AddRow("inv-1", orgA, "a@b.com", "role-1", nil, exp, false))

	gotA, err := repoA.GetByToken(context.Background(), token)
	if err != nil {
		t.Fatalf("org A GetByToken: %v", err)
	}
	if gotA == nil || gotA.OrganizationID != orgA {
		t.Fatalf("org A invite = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("FROM invite_tokens").
		WithArgs(orgB, tokenHash).
		WillReturnError(sql.ErrNoRows)

	gotB, err := repoB.GetByToken(context.Background(), token)
	if err != nil {
		t.Fatalf("org B GetByToken: %v", err)
	}
	if gotB != nil {
		t.Fatalf("expected nil cross-org invite, got %+v", gotB)
	}
}
