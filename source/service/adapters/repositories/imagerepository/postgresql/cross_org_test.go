package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/imagerepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/image"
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

// A row that exists in org B must be invisible when queried from org A:
// the WHERE organization_id = $1 filter turns it into sql.ErrNoRows,
// which the adapter maps to (nil, nil).
func TestGetByID_CrossOrgReturnsNil(t *testing.T) {
	r, mock, cleanup := setupOrg(t, orgA)
	defer cleanup()

	mock.ExpectQuery("SELECT (.+) FROM med_images").
		WithArgs(orgA, "img-of-org-b").
		WillReturnError(sql.ErrNoRows)

	got, err := r.GetByID(context.Background(), "img-of-org-b")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil for cross-org row, got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The same id under two orgs resolves to two different rows; each query
// is scoped by its own organization_id.
func TestGetByID_SameIDDifferentOrgs(t *testing.T) {
	const sharedID = "img-shared"
	cols := []string{"id", "owner_kind", "owner_id", "bucket", "object_path", "content_type", "size_bytes", "checksum", "uploaded_by", "created_at"}

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("SELECT (.+) FROM med_images").
		WithArgs(orgA, sharedID).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(sharedID, "USER_AVATAR", "acct-a", "media", orgA+"/USER_AVATAR/"+sharedID, "image/png", 10, "", "acct-a", time.Now()))

	gotA, err := repoA.GetByID(context.Background(), sharedID)
	if err != nil || gotA == nil {
		t.Fatalf("org A GetByID: %v %+v", err, gotA)
	}
	if gotA.ObjectPath != orgA+"/USER_AVATAR/"+sharedID {
		t.Fatalf("org A object path = %q", gotA.ObjectPath)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("SELECT (.+) FROM med_images").
		WithArgs(orgB, sharedID).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(sharedID, "ORG_LOGO", "org-b", "media", orgB+"/ORG_LOGO/"+sharedID, "image/png", 20, "", "acct-b", time.Now()))

	gotB, err := repoB.GetByID(context.Background(), sharedID)
	if err != nil || gotB == nil {
		t.Fatalf("org B GetByID: %v %+v", err, gotB)
	}
	if gotB.ObjectPath != orgB+"/ORG_LOGO/"+sharedID {
		t.Fatalf("org B object path = %q", gotB.ObjectPath)
	}
}

func TestDelete_ScopedToOrg(t *testing.T) {
	r, mock, cleanup := setupOrg(t, orgA)
	defer cleanup()

	mock.ExpectExec("DELETE FROM med_images").
		WithArgs(orgA, "img-1").
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := r.Delete(context.Background(), "img-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreate_UsesBoundOrg(t *testing.T) {
	r, mock, cleanup := setupOrg(t, orgA)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO med_images").
		WithArgs(orgA, "USER_AVATAR", "acct-a", "media", "image/png", int64(1024), "", "acct-a").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("img-new"))

	id, err := r.Create(context.Background(), image.Image{
		Owner:       image.OwnerRef{Kind: image.OwnerUserAvatar, ID: "acct-a"},
		Bucket:      "media",
		ContentType: "image/png",
		Size:        1024,
		UploadedBy:  "acct-a",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != "img-new" {
		t.Fatalf("id = %q", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
