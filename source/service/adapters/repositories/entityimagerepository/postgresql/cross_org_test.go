package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/entityimagerepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/image"
	pg "naokiagents/service/infrastructure/postgresql"
)

func setupOrg(t *testing.T, orgID string) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db), currentorganization.New(orgID)), mock, func() { db.Close() }
}

func TestGetAvatar_ScopedToOrg(t *testing.T) {
	r, mock, cleanup := setupOrg(t, "org-a")
	defer cleanup()

	mock.ExpectQuery("SELECT avatar_image_id FROM org_members").
		WithArgs("org-a", "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{"avatar_image_id"}).AddRow("img-1"))

	got, err := r.Get(context.Background(), image.OwnerUserAvatar, "acct-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "img-1" {
		t.Fatalf("avatar = %q", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSetAgentImage_ReturnsPrevious(t *testing.T) {
	r, mock, cleanup := setupOrg(t, "org-a")
	defer cleanup()

	mock.ExpectQuery("UPDATE org_agents").
		WithArgs("org-a", "agent-1", "img-new").
		WillReturnRows(sqlmock.NewRows([]string{"old"}).AddRow("img-old"))

	prev, err := r.Set(context.Background(), image.OwnerAgentImage, "agent-1", "img-new")
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if prev != "img-old" {
		t.Fatalf("previous = %q", prev)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSetOrgLogo_UsesBoundOrg(t *testing.T) {
	r, mock, cleanup := setupOrg(t, "org-a")
	defer cleanup()

	// ownerID is ignored for ORG_LOGO — the entity is the bound org.
	mock.ExpectQuery("UPDATE org_organizations").
		WithArgs("org-a", "img-new").
		WillReturnRows(sqlmock.NewRows([]string{"old"}).AddRow(nil))

	prev, err := r.Set(context.Background(), image.OwnerOrgLogo, "ignored", "img-new")
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if prev != "" {
		t.Fatalf("expected empty previous, got %q", prev)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSet_UnknownKind(t *testing.T) {
	r, _, cleanup := setupOrg(t, "org-a")
	defer cleanup()
	if _, err := r.Set(context.Background(), image.OwnerProjectAttachment, "x", "y"); err == nil {
		t.Fatal("expected error for a non-single-image kind")
	}
}
