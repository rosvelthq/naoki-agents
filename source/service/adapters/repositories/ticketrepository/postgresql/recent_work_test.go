package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/ports/output"
	pg "naokiagents/service/infrastructure/postgresql"
)

var recentWorkColumns = []string{
	"id", "name", "kind", "status", "substatus", "agentic", "project_id", "project_name", "creator",
	"members", "chat_thread_id", "last_activity", "awaiting",
}

func TestRecentWork_ScopedToTheCurrentOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewWorkStatusRepository(pg.New(db), currentorganization.New(orgA))

	since := time.Date(2026, 10, 6, 9, 0, 0, 0, time.FixedZone("x", -3*3600))
	at := time.Date(2026, 10, 7, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`WITH base AS .+FROM tkt_tickets t.+WHERE t.organization_id = \$1.+AWAITING_USER.+LIMIT \$5`).
		WithArgs(orgA, since.UTC(), "proj-1", "acct-1", 100).
		WillReturnRows(sqlmock.NewRows(recentWorkColumns).
			AddRow("t-1", "Fix login", "INTERACTIVE", "IN_PROGRESS", "IN_PROGRESS", "", "proj-1", "Web", "acct-1",
				"{acct-1,acct-2}", "chat-1", at, true).
			AddRow("t-2", "Docs", "STANDARD", "IN_REVIEW", "IN_REVIEW", "APPROVED", "proj-1", "Web", "",
				"{}", "", at, nil))

	got, err := r.RecentWork(context.Background(), output.WorkStatusQuery{
		Since: since, ProjectID: " proj-1 ", AccountID: "acct-1", Limit: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d items", len(got))
	}
	first := got[0]
	if first.TicketID != "t-1" || first.ProjectName != "Web" || len(first.MemberAccountIDs) != 2 ||
		first.MemberAccountIDs[1] != "acct-2" || first.ChatThreadID != "chat-1" || !first.AwaitingUser || !first.LastActivityAt.Equal(at) {
		t.Fatalf("first = %+v", first)
	}
	if second := got[1]; second.AwaitingUser || len(second.MemberAccountIDs) != 0 || second.Agentic != "APPROVED" {
		t.Fatalf("second = %+v", second)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
