package postgresql_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	"naokiagents/service/core/domain/organization"
	pg "naokiagents/service/infrastructure/postgresql"
)

// Create

func TestCreate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("INSERT INTO org_organizations").
		WithArgs("Personal", "ns-personal", "a-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("org-1"))

	id, err := r.Create(context.Background(), organization.Organization{
		Name: "Personal", Namespace: "ns-personal", CreatorAccountID: "a-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "org-1" {
		t.Errorf("id = %q, want %q", id, "org-1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("INSERT INTO org_organizations").
		WithArgs("Personal", "ns-personal", "a-1").
		WillReturnError(errors.New("db error"))

	_, err = r.Create(context.Background(), organization.Organization{
		Name: "Personal", Namespace: "ns-personal", CreatorAccountID: "a-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// AddMember

func TestAddMember_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO org_members").
		WithArgs("a-1", "org-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAddMember_Duplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO org_members").
		WithArgs("a-1", "org-1").
		WillReturnError(errors.New("unique_violation"))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestListByAccount_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT o.id, o.name, o.namespace, o.creator_account_id").
		WithArgs("a-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "namespace", "creator_account_id", "is_organization_owner", "role_id"}).
			AddRow("org-1", "Personal", "ns-personal", "a-1", true, nil))

	items, err := r.ListByAccount(context.Background(), "a-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].ID != "org-1" || items[0].Name != "Personal" {
		t.Fatalf("items = %#v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestAddMember_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO org_members").
		WithArgs("a-1", "org-1").
		WillReturnError(errors.New("db error"))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ListMembers

func TestListMembers_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	roleID := "role-1"
	mock.ExpectQuery("SELECT om.id, om.account_id, om.organization_id, om.is_organization_owner, om.role_id, om.status").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "account_id", "organization_id", "is_organization_owner", "role_id", "status"}).
			AddRow("mem-1", "a-1", "org-1", true, nil, "ACTIVE").
			AddRow("mem-2", "a-2", "org-1", false, roleID, "ACTIVE"))

	members, err := r.ListMembers(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}
	if members[1].RoleID == nil || *members[1].RoleID != "role-1" {
		t.Errorf("members[1].RoleID = %v, want %q", members[1].RoleID, "role-1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestListMembers_Empty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT om.id, om.account_id, om.organization_id, om.is_organization_owner, om.role_id, om.status").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "account_id", "organization_id", "is_organization_owner", "role_id", "status"}))

	members, err := r.ListMembers(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("expected 0 members, got %d", len(members))
	}
}

func TestListMembers_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT om.id, om.account_id, om.organization_id, om.is_organization_owner, om.role_id, om.status").
		WithArgs("org-1").
		WillReturnError(errors.New("db error"))

	_, err = r.ListMembers(context.Background(), "org-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCountActiveMembers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	n, err := r.CountActiveMembers(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("n = %d", n)
	}
}
