package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
	pg "naokiagents/service/infrastructure/postgresql"
)

const (
	orgA = "00000000-0000-0000-0000-00000000000a"
	orgB = "00000000-0000-0000-0000-00000000000b"
)

func newMock(t *testing.T) (*repo.Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return repo.NewRepository(pg.New(db)), mock
}

func note(org string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: org, Kind: memory.NoteLesson, Status: memory.NoteActive,
		Title: "Use pnpm", Body: "The repo uses pnpm workspaces.", Origin: memory.OriginAgent,
		ContentHash: memory.ContentHash("Use pnpm"),
	}
}

// Every method binds the organization as the first argument of its statement.
func TestEveryMethodBindsTheOrganization(t *testing.T) {
	ctx := context.Background()
	scope := memory.OrgScope{ProjectID: "p", RepositoryID: "r"}
	calls := map[string]func(r *repo.Repository, m sqlmock.Sqlmock){
		"Get": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("FROM mem_org_memories WHERE organization_id = \\$1").WithArgs(orgA, "n1").
				WillReturnRows(sqlmock.NewRows([]string{"x"}))
			_, _ = r.Get(ctx, orgA, "n1")
		},
		"ListIndex": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("organization_id = \\$1").WithArgs(orgA, "r", "p", "").
				WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "title", "tags"}))
			_, _ = r.ListIndex(ctx, orgA, scope)
		},
		"Search": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("organization_id = \\$1").WithArgs(orgA, "r", "p", "", "pnpm", sqlmock.AnyArg(), 5).
				WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "title", "tags"}))
			_, _ = r.Search(ctx, orgA, scope, "pnpm", nil, 5)
		},
		"Archive": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("WHERE organization_id = \\$1 AND id = \\$2").WithArgs(orgA, "n1").
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.Archive(ctx, orgA, "n1")
		},
		"Supersede": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("WHERE organization_id = \\$1 AND id = \\$2").WithArgs(orgA, "n1", "n2").
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.Supersede(ctx, orgA, "n1", "n2")
		},
		"ApplyCounters": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("n.organization_id = \\$1").WithArgs(orgA, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.ApplyCounters(ctx, orgA, []memory.CounterDelta{{NoteID: "n1", Uses: 1, UsedAt: time.Now()}})
		},
		"Create": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("INSERT INTO mem_org_memories").
				WithArgs(orgA, nil, nil, "LESSON", "ACTIVE", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
					"AGENT", sqlmock.AnyArg(), nil, nil, nil, nil, sqlmock.AnyArg(), 100).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n1"))
			_, _ = r.Create(ctx, orgA, note(orgA))
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			r, m := newMock(t)
			call(r, m)
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCreateRejectsANoteOfAnotherOrganization(t *testing.T) {
	r, _ := newMock(t)
	if _, err := r.Create(context.Background(), orgA, note(orgB)); err == nil {
		t.Fatal("expected an error when the note names another organization")
	}
}

func TestCreateMapsUniqueViolationToDuplicate(t *testing.T) {
	r, m := newMock(t)
	m.ExpectQuery("INSERT INTO mem_org_memories").WillReturnError(errString("pq: duplicate key (SQLSTATE 23505)"))
	_, err := r.Create(context.Background(), orgA, note(orgA))
	if err != memory.ErrDuplicateNote {
		t.Fatalf("err = %v, want ErrDuplicateNote", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestCreateStoresTheDefaultTrustOfItsOrigin(t *testing.T) {
	r, m := newMock(t)
	n := note(orgA)
	n.Origin = memory.OriginRepoDoc
	m.ExpectQuery("INSERT INTO mem_org_memories").
		WithArgs(orgA, nil, nil, "LESSON", "ACTIVE", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			"REPO_DOC", sqlmock.AnyArg(), nil, nil, nil, nil, sqlmock.AnyArg(), 50).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n1"))
	if _, err := r.Create(context.Background(), orgA, n); err != nil {
		t.Fatal(err)
	}
}

func TestCreateMapsTheActiveMapIndexToItsOwnError(t *testing.T) {
	r, m := newMock(t)
	m.ExpectQuery("INSERT INTO mem_org_memories").
		WillReturnError(&pq.Error{Code: "23505", Constraint: "mem_org_memories_repo_map_idx"})
	n := note(orgA)
	n.Kind, n.RepositoryID = memory.NoteMap, "r"
	if _, err := r.Create(context.Background(), orgA, n); err != memory.ErrActiveMapExists {
		t.Fatalf("err = %v", err)
	}
}
