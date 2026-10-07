package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
)

// The management methods bind the organization as $1 too.
func TestEveryManagementMethodBindsTheOrganization(t *testing.T) {
	ctx := context.Background()
	scope := memory.OrgScope{ProjectID: "p", RepositoryIDs: []string{"r1", "r2"}, Audience: "session"}
	calls := map[string]func(r *repo.Repository, m sqlmock.Sqlmock){
		"List": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("WHERE n.organization_id = \\$1").
				WithArgs(orgA, "ACTIVE", "", nil, nil, nil, nil, memory.OrgNotesPageMax).
				WillReturnRows(sqlmock.NewRows([]string{"x"}))
			_, _ = r.List(ctx, orgA, memory.OrgNoteFilter{Status: memory.NoteActive})
		},
		"GetView": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("WHERE n.organization_id = \\$1 AND n.id = \\$2").WithArgs(orgA, "n1").
				WillReturnRows(sqlmock.NewRows([]string{"x"}))
			_, _ = r.GetView(ctx, orgA, "n1")
		},
		"ListRepositoryContext": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("WHERE n.organization_id = \\$1").
				WithArgs(orgA, sqlmock.AnyArg(), "p", "session").
				WillReturnRows(sqlmock.NewRows([]string{"x"}))
			_, _ = r.ListRepositoryContext(ctx, orgA, scope)
		},
		"ListIndex over a set of repositories": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("organization_id = \\$1 .*repository_id = ANY\\(\\$2::uuid\\[\\]\\)").
				WithArgs(orgA, sqlmock.AnyArg(), "p", "session").
				WillReturnRows(sqlmock.NewRows([]string{"id", "kind", "title", "tags"}))
			_, _ = r.ListIndex(ctx, orgA, scope)
		},
		"CountProposed": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectQuery("WHERE organization_id = \\$1").WithArgs(orgA).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			_, _ = r.CountProposed(ctx, orgA)
		},
		"UpdateContent": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("WHERE organization_id = \\$1 AND id = \\$2").WithArgs(orgA, "n1", "t", "b", "h").
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.UpdateContent(ctx, orgA, "n1", "t", "b", "h")
		},
		"SetStatus": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("WHERE organization_id = \\$1 AND id = \\$2").
				WithArgs(orgA, "n1", "ARCHIVED", sqlmock.AnyArg(), "acc").
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.SetStatus(ctx, orgA, "n1", []memory.NoteStatus{memory.NoteProposed}, memory.NoteArchived, "acc")
		},
		"Delete": func(r *repo.Repository, m sqlmock.Sqlmock) {
			m.ExpectExec("WHERE organization_id = \\$1 AND id = \\$2").WithArgs(orgA, "n1").
				WillReturnResult(sqlmock.NewResult(0, 1))
			_ = r.Delete(ctx, orgA, "n1")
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

func TestChangesToNoRowAreNotFound(t *testing.T) {
	ctx := context.Background()
	r, m := newMock(t)
	m.ExpectExec("UPDATE mem_org_memories").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectExec("UPDATE mem_org_memories").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectExec("DELETE FROM mem_org_memories").WillReturnResult(sqlmock.NewResult(0, 0))
	if err := r.UpdateContent(ctx, orgB, "n1", "t", "b", "h"); err != memory.ErrNoteNotFound {
		t.Fatalf("UpdateContent = %v", err)
	}
	if err := r.SetStatus(ctx, orgB, "n1", []memory.NoteStatus{memory.NoteActive}, memory.NoteArchived, ""); err != memory.ErrNoteNotFound {
		t.Fatalf("SetStatus = %v", err)
	}
	if err := r.Delete(ctx, orgB, "n1"); err != memory.ErrNoteNotFound {
		t.Fatalf("Delete = %v", err)
	}
}

func TestChangesMapUniquenessToDomainErrors(t *testing.T) {
	ctx := context.Background()
	r, m := newMock(t)
	m.ExpectExec("UPDATE mem_org_memories").WillReturnError(&pq.Error{Code: "23505", Constraint: "mem_org_memories_dedupe_idx"})
	m.ExpectExec("UPDATE mem_org_memories").WillReturnError(&pq.Error{Code: "23505", Constraint: "mem_org_memories_repo_map_idx"})
	if err := r.UpdateContent(ctx, orgA, "n1", "t", "b", "h"); err != memory.ErrDuplicateNote {
		t.Fatalf("UpdateContent = %v", err)
	}
	if err := r.SetStatus(ctx, orgA, "n1", []memory.NoteStatus{memory.NoteArchived}, memory.NoteActive, ""); err != memory.ErrActiveMapExists {
		t.Fatalf("SetStatus = %v", err)
	}
}

func TestListRepositoryContextWithoutRepositoriesQueriesNothing(t *testing.T) {
	r, m := newMock(t)
	got, err := r.ListRepositoryContext(context.Background(), orgA, memory.OrgScope{ProjectID: "p", RepositoryIDs: []string{}})
	if err != nil || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
