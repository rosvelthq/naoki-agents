//go:build integration

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	. "naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

// These are integration tests rather than fixtures shared between packages:
// every test gets a new organization and never depends on seed data.
func integrationService(t *testing.T) (Conversations, *sql.DB, string, string, string) {
	t.Helper()
	dsn := os.Getenv("CONVERSATIONS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CONVERSATIONS_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	var account, org, agent string
	if err := db.QueryRowContext(ctx, `INSERT INTO idn_accounts (id,rid,name) VALUES (uuidv7(),uuidv7(),'conversations integration') RETURNING id`).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO org_organizations (id,name,namespace,creator_account_id) VALUES (uuidv7(),'conversations integration','conv-'||uuidv7()::text,$1) RETURNING id`, account).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO org_agents (organization_id,id,name) VALUES ($1,uuidv7(),'agent-'||uuidv7()::text) RETURNING id`, org).Scan(&agent); err != nil {
		t.Fatal(err)
	}
	return New(db), db, org, account, agent
}

func userMessage(t *testing.T, account string) NewMessage {
	t.Helper()
	p, err := NewPayload(UserView{Text: "hello"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return NewMessage{Type: TypeUser, AccountID: &account, Payload: p}
}

func assistantMessage(t *testing.T, agent, turn string) NewMessage {
	t.Helper()
	p, err := NewPayload(AssistantView{Text: "answer"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return NewMessage{Type: TypeAssistant, AgentID: &agent, TurnID: &turn, Payload: p}
}

func newThread(t *testing.T, svc Conversations, org, account string) Thread {
	t.Helper()
	th, err := svc.CreateThread(context.Background(), CreateThread{OrganizationID: org, Type: ThreadAssistant, CreatedBy: &account, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func dbUUID(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT uuidv7()`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func integrationTickets(t *testing.T, db *sql.DB, org string) (string, string) {
	t.Helper()
	ctx := context.Background()
	var project, tracker, origin, target string
	if err := db.QueryRowContext(ctx, `INSERT INTO prj_projects (organization_id,name) VALUES ($1,'fork-'||uuidv7()::text) RETURNING id`, org).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO tkt_trackers (organization_id,project_id,name,alias,integration) VALUES ($1,$2,'fork','fork-'||uuidv7()::text,'INTERNAL') RETURNING id`, org, project).Scan(&tracker); err != nil {
		t.Fatal(err)
	}
	for _, out := range []*string{&origin, &target} {
		if err := db.QueryRowContext(ctx, `INSERT INTO tkt_tickets (organization_id,ticket_tracker_id,name,kind,status) VALUES ($1,$2,'fork','INTERACTIVE','IN_PROGRESS') RETURNING id`, org, tracker).Scan(out); err != nil {
			t.Fatal(err)
		}
	}
	return origin, target
}

func TestIntegrationAppendSerializesPositions(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	th := newThread(t, svc, org, account)
	var wg sync.WaitGroup
	errc := make(chan error, 100)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				_, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{userMessage(t, account)}})
				errc <- err
			}
		}()
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := svc.List(context.Background(), List{OrganizationID: org, ThreadID: th.ID, Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Messages) != 100 {
		t.Fatalf("got %d rows", len(p.Messages))
	}
	positions := make([]int, 0, 100)
	for _, m := range p.Messages {
		positions = append(positions, int(*m.Position))
	}
	sort.Ints(positions)
	for i, p := range positions {
		if p != i+1 {
			t.Fatalf("position %d = %d", i+1, p)
		}
	}
}

func TestIntegrationAppendSpawnedRecordsBothDirections(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	th := newThread(t, svc, org, account)
	_, target := integrationTickets(t, db, org)

	row, err := svc.AppendSpawned(context.Background(), AppendSpawned{
		OrganizationID: org,
		ThreadID:       th.ID,
		TicketID:       target,
		TicketKind:     "session",
		Name:           "Implement checkout",
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.Type != TypeEvent || row.Position == nil {
		t.Fatalf("spawned row = %#v", row)
	}
	var view EventView
	if err := row.Payload.DecodeView(&view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != EventSpawned || view.TicketID != target || view.TicketKind != "session" || view.Name != "Implement checkout" {
		t.Fatalf("spawned view = %#v", view)
	}
	var originThread string
	var originPosition int64
	if err := db.QueryRow(`SELECT origin_thread_id,origin_position FROM tkt_tickets WHERE organization_id=$1 AND id=$2`, org, target).Scan(&originThread, &originPosition); err != nil {
		t.Fatal(err)
	}
	if originThread != th.ID || originPosition != *row.Position {
		t.Fatalf("origin = (%q,%d), row = (%q,%d)", originThread, originPosition, th.ID, *row.Position)
	}
}

func TestIntegrationAppendSpawnedFailureLeavesOriginNull(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	_, target := integrationTickets(t, db, org)
	chat, err := svc.CreateThread(context.Background(), CreateThread{
		OrganizationID: org,
		Type:           ThreadChat,
		CreatedBy:      &account,
		Members:        []string{account},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AppendSpawned(context.Background(), AppendSpawned{
		OrganizationID: org,
		ThreadID:       chat.ID,
		TicketID:       target,
		TicketKind:     "session",
		Name:           "Must not trace",
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
	var originThread sql.NullString
	var originPosition sql.NullInt64
	if err := db.QueryRow(`SELECT origin_thread_id::text,origin_position FROM tkt_tickets WHERE organization_id=$1 AND id=$2`, org, target).Scan(&originThread, &originPosition); err != nil {
		t.Fatal(err)
	}
	if originThread.Valid || originPosition.Valid {
		t.Fatalf("origin survived failed event: thread=%v position=%v", originThread, originPosition)
	}
}

func TestIntegrationTailWindowAndQueuedPublish(t *testing.T) {
	svc, db, org, account, agent := integrationService(t)
	th := newThread(t, svc, org, account)
	turn := dbUUID(t, db)
	_, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{assistantMessage(t, agent, turn), assistantMessage(t, agent, turn), assistantMessage(t, agent, turn), assistantMessage(t, agent, turn)}})
	if err != nil {
		t.Fatal(err)
	}
	tail, err := svc.Tail(context.Background(), Tail{OrganizationID: org, ThreadID: th.ID, MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(tail) != 2 || *tail[0].Position != 3 || *tail[1].Position != 4 {
		t.Fatalf("tail window: %#v", tail)
	}
	queued, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Queue: true, Messages: []NewMessage{userMessage(t, account), userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	if queued[0].Position != nil || queued[0].PublishedAt != nil || queued[1].Position != nil || queued[1].PublishedAt != nil {
		t.Fatalf("queued rows need nil position and published_at: %#v", queued)
	}
	published, err := svc.Publish(context.Background(), Publish{OrganizationID: org, ThreadID: th.ID, MessageIDs: []string{queued[0].ID, queued[1].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if *published[0].Position != 5 || *published[1].Position != 6 {
		t.Fatalf("publish positions: %#v", published)
	}
	if published[0].PublishedAt == nil || published[1].PublishedAt == nil {
		t.Fatalf("published rows need published_at: %#v", published)
	}
	_, err = svc.Publish(context.Background(), Publish{OrganizationID: org, ThreadID: th.ID, MessageIDs: []string{queued[0].ID}})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestIntegrationMutationRedactionAndLeases(t *testing.T) {
	svc, db, org, account, agent := integrationService(t)
	th := newThread(t, svc, org, account)
	user, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.EditUserMessage(context.Background(), EditUserMessage{OrganizationID: org, ThreadID: th.ID, MessageID: user[0].ID, AccountID: account, Text: "changed"})
	if err != nil {
		t.Fatal(err)
	}
	var view UserView
	if err := updated.Payload.DecodeView(&view); err != nil || view.Text != "changed" {
		t.Fatalf("view: %+v %v", view, err)
	}
	wrong := dbUUID(t, db)
	_, err = svc.EditUserMessage(context.Background(), EditUserMessage{OrganizationID: org, ThreadID: th.ID, MessageID: user[0].ID, AccountID: wrong, Text: "no"})
	if !errors.Is(err, ErrNotEditable) {
		t.Fatalf("want non editable, got %v", err)
	}
	turn := dbUUID(t, db)
	p, err := NewPayload(AssistantView{Text: "answer", Calls: []CallView{{ID: "call", Name: "read", Preview: "read"}}}, AssistantLLM{Calls: []CallLLM{{ID: "call", Arguments: []byte(`{}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeAssistant, AgentID: &agent, TurnID: &turn, Payload: p}}})
	if err != nil {
		t.Fatal(err)
	}
	n, err := svc.Redact(context.Background(), Redact{OrganizationID: org, ThreadID: th.ID, Types: []Type{TypeAssistant}, Before: time.Now().Add(time.Minute)})
	if err != nil || n != 1 {
		t.Fatalf("redact %d %v", n, err)
	}
	lease, err := svc.AcquireLease(context.Background(), AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AcquireLease(context.Background(), AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if !errors.Is(err, ErrLeaseBusy) {
		t.Fatalf("want lease busy: %v", err)
	}
	if err = svc.ReleaseLease(context.Background(), ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, LeaseID: lease.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationThreadsAndForkHistory(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	parent := newThread(t, svc, org, account)
	if _, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: parent.ID, Messages: []NewMessage{userMessage(t, account), userMessage(t, account), userMessage(t, account)}}); err != nil {
		t.Fatal(err)
	}
	child, err := svc.ForkThread(context.Background(), ForkThread{OrganizationID: org, ThreadID: parent.ID, AtPosition: 2, CreatedBy: &account})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: child.ID, Messages: []NewMessage{userMessage(t, account)}}); err != nil {
		t.Fatal(err)
	}
	page, err := svc.List(context.Background(), List{OrganizationID: org, ThreadID: child.ID, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 3 || *page.Messages[2].Position != 3 {
		t.Fatalf("fork history = %#v", page.Messages)
	}
	threads, err := svc.ListThreads(context.Background(), ListThreads{OrganizationID: org, AccountID: account})
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 1 || threads[0].ID != parent.ID {
		t.Fatalf("member threads = %#v", threads)
	}
	yes, no, title := true, false, "renombrado"
	if _, err := svc.UpdateThread(context.Background(), UpdateThread{OrganizationID: org, ThreadID: parent.ID, Archived: &yes, Title: &title}); err != nil {
		t.Fatal(err)
	}
	threads, err = svc.ListThreads(context.Background(), ListThreads{OrganizationID: org, AccountID: account})
	if err != nil || len(threads) != 0 {
		t.Fatalf("active threads = %#v, %v", threads, err)
	}
	// Archived=true lists archived threads ONLY (the legacy chat semantics).
	threads, err = svc.ListThreads(context.Background(), ListThreads{OrganizationID: org, AccountID: account, Archived: true})
	if err != nil || len(threads) != 1 || threads[0].Title == nil || *threads[0].Title != title {
		t.Fatalf("archived threads = %#v, %v", threads, err)
	}
	unarchived, err := svc.UpdateThread(context.Background(), UpdateThread{OrganizationID: org, ThreadID: parent.ID, Archived: &no})
	if err != nil || unarchived.ArchivedAt != nil {
		t.Fatalf("unarchive = %#v, %v", unarchived, err)
	}
}

func TestIntegrationAppendIsIdempotentAndPayloadReplacementKeepsPosition(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	th := newThread(t, svc, org, account)
	first := userMessage(t, account)
	first.ID = dbUUID(t, db)
	second := userMessage(t, account)
	second.ID = dbUUID(t, db)
	batch := []NewMessage{first, second}
	inserted, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: batch})
	if err != nil || len(inserted) != 2 || inserted[0].ID != first.ID || inserted[1].ID != second.ID || inserted[0].PublishedAt == nil || inserted[1].PublishedAt == nil {
		t.Fatalf("explicit ID: %#v, %v", inserted, err)
	}
	before := *inserted[0].Position
	retried, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: batch})
	if err != nil || !reflect.DeepEqual(retried, inserted) {
		t.Fatalf("idempotent append: %#v, %v", retried, err)
	}
	third := userMessage(t, account)
	third.ID = dbUUID(t, db)
	mixed, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{first, third}})
	if err != nil || len(mixed) != 2 || *mixed[0].Position != 1 || *mixed[1].Position != 3 {
		t.Fatalf("idempotent row must not consume a position: %#v, %v", mixed, err)
	}
	p, err := NewPayload(UserView{Text: "replacement"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	replaced, err := svc.ReplacePayload(context.Background(), ReplacePayload{OrganizationID: org, ThreadID: th.ID, MessageID: first.ID, Payload: p})
	if err != nil || *replaced.Position != before {
		t.Fatalf("replacement: %#v, %v", replaced, err)
	}
	page, err := svc.List(context.Background(), List{OrganizationID: org, ThreadID: th.ID, Limit: 10})
	if err != nil || len(page.Messages) != 3 {
		t.Fatalf("idempotent append left rows: %#v, %v", page, err)
	}
	other := newThread(t, svc, org, account)
	if _, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: other.ID, Messages: []NewMessage{first}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("id from another thread must be invalid, got %v", err)
	}
	if err := svc.DeleteUserMessage(context.Background(), DeleteUserMessage{OrganizationID: org, ThreadID: th.ID, MessageID: first.ID, AccountID: account}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetMessage(context.Background(), GetMessage{OrganizationID: org, ThreadID: th.ID, MessageID: first.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted row: %v", err)
	}
	lease, err := svc.AcquireLease(context.Background(), AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ReleaseLease(context.Background(), ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, LeaseID: dbUUID(t, db)}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("wrong lease release: %v", err)
	}
	if err := svc.ReleaseLease(context.Background(), ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, LeaseID: lease.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationVersionMarksFollowForkLineage(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	parent, err := svc.CreateThread(context.Background(), CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	turns, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: parent.ID, Messages: []NewMessage{userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	turn := turns[0]
	ended, err := NewPayload(EventView{Kind: EventTurnEnded, Status: TurnCompleted}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: parent.ID, Messages: []NewMessage{{Type: TypeEvent, TurnID: &turn.ID, Payload: ended}}}); err != nil {
		t.Fatal(err)
	}
	name := "before restore"
	mark, err := svc.SetVersionMark(context.Background(), SetVersionMark{OrganizationID: org, TurnID: turn.ID, TicketID: dbUUID(t, db), Name: &name, Favorite: true, UpdatedBy: account})
	if err != nil || mark == nil || mark.Name == nil || *mark.Name != name || !mark.Favorite {
		t.Fatalf("set mark = %#v, %v", mark, err)
	}
	child, err := svc.ForkThread(context.Background(), ForkThread{OrganizationID: org, ThreadID: parent.ID, AtPosition: 2})
	if err != nil {
		t.Fatal(err)
	}
	marks, err := svc.ListVersionMarks(context.Background(), ListVersionMarks{OrganizationID: org, ThreadID: child.ID})
	if err != nil || len(marks) != 1 || marks[0].TurnID != turn.ID {
		t.Fatalf("child marks = %#v, %v", marks, err)
	}
	deleted, err := svc.SetVersionMark(context.Background(), SetVersionMark{OrganizationID: org, TurnID: turn.ID, TicketID: dbUUID(t, db), UpdatedBy: account})
	if err != nil || deleted != nil {
		t.Fatalf("delete mark = %#v, %v", deleted, err)
	}
	marks, err = svc.ListVersionMarks(context.Background(), ListVersionMarks{OrganizationID: org, ThreadID: child.ID})
	if err != nil || len(marks) != 0 {
		t.Fatalf("marks after delete = %#v, %v", marks, err)
	}
}

func TestIntegrationSendLeaseAlsoSerializesChatThreads(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	chat, err := svc.CreateThread(context.Background(), CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := svc.AcquireLease(context.Background(), AcquireLease{OrganizationID: org, ThreadID: chat.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ReleaseLease(context.Background(), ReleaseLease{OrganizationID: org, ThreadID: chat.ID, Kind: LeaseSend, LeaseID: lease.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationTailWindowStaysBoundedAtOneThousandRows(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	th := newThread(t, svc, org, account)
	rows := make([]NewMessage, 1000)
	for i := range rows {
		rows[i] = userMessage(t, account)
	}
	if _, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: rows}); err != nil {
		t.Fatal(err)
	}
	tail, err := svc.Tail(context.Background(), Tail{OrganizationID: org, ThreadID: th.ID, MaxRows: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(tail) != 50 || *tail[0].Position != 951 || *tail[49].Position != 1000 {
		t.Fatalf("bounded tail returned %d rows, want 50", len(tail))
	}
	var plan string
	if err := db.QueryRow(`EXPLAIN (ANALYZE, FORMAT JSON) `+store.LineageCTE+` SELECT `+store.MessageColumns+` FROM lineage l CROSS JOIN LATERAL (SELECT m.* FROM thr_messages m WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL AND m.position<=l.max_position ORDER BY m.position DESC LIMIT $3) m ORDER BY m.position DESC LIMIT $3`, org, th.ID, 50).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	var explained []map[string]any
	if err := json.Unmarshal([]byte(plan), &explained); err != nil {
		t.Fatal(err)
	}
	read := messageRowsRead(explained[0]["Plan"].(map[string]any))
	if read > 50 {
		t.Fatalf("tail read %.0f message rows for a 50-row window", read)
	}
}

func messageRowsRead(node map[string]any) float64 {
	var rows float64
	if node["Relation Name"] == "thr_messages" {
		rows = node["Actual Rows"].(float64) * node["Actual Loops"].(float64)
	}
	if children, ok := node["Plans"].([]any); ok {
		for _, child := range children {
			rows += messageRowsRead(child.(map[string]any))
		}
	}
	return rows
}

// A lease is expired by the database clock that stamped it, never by the
// caller's: backdating started_at in the database must free it for another
// send, and the previous holder must learn it lost the lease.
func TestIntegrationExpiredLeaseIsTakenOverByDatabaseClock(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE thr_threads SET current_send_started_at = now() - interval '2 minutes' WHERE organization_id=$1 AND id=$2`, org, th.ID); err != nil {
		t.Fatal(err)
	}
	second, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute})
	if err != nil {
		t.Fatalf("an expired lease must be taken over, got %v", err)
	}
	if err := svc.ReleaseLease(ctx, ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, LeaseID: first.ID}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("the previous holder must get ErrLeaseLost, got %v", err)
	}
	if _, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute}); !errors.Is(err, ErrLeaseBusy) {
		t.Fatalf("a live lease must stay busy, got %v", err)
	}
	if err := svc.ReleaseLease(ctx, ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseSend, LeaseID: second.ID}); err != nil {
		t.Fatal(err)
	}
}

// Replies are a live feature of DISCUSSION threads: a row written with a
// parent must come back with it, and the database must keep refusing replies
// where they are not allowed.
func TestIntegrationRepliesKeepTheirParent(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	user := func(text string, parent *string) NewMessage {
		p, err := NewPayload(UserView{Text: text}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return NewMessage{Type: TypeUser, AccountID: &account, ParentMessageID: parent, Payload: p}
	}
	disc, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadDiscussion, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	top, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: disc.ID, Messages: []NewMessage{user("pregunta", nil)}})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: disc.ID, Messages: []NewMessage{user("respuesta", &top[0].ID)}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetMessage(ctx, GetMessage{OrganizationID: org, ThreadID: disc.ID, MessageID: reply[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.ParentMessageID == nil || *got.ParentMessageID != top[0].ID {
		t.Fatalf("reply lost its parent: %v", got.ParentMessageID)
	}
	chat, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: chat.ID, Messages: []NewMessage{user("hola", nil)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: chat.ID, Messages: []NewMessage{user("no", &first[0].ID)}}); err == nil {
		t.Fatal("a reply on a CHAT thread must be refused by the database")
	}
}

// The holder refreshes its own lease by re-acquiring it (agentic heartbeat);
// anyone else still finds it busy.
func TestIntegrationLeaseHolderRefreshes(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadDiscussion, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	id := dbUUID(t, db)
	if _, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, AccountID: account, LeaseID: id, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE thr_threads SET agentic_send_started_at = now() - interval '50 seconds' WHERE organization_id=$1 AND id=$2`, org, th.ID); err != nil {
		t.Fatal(err)
	}
	refreshed, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, AccountID: account, LeaseID: id, Timeout: time.Minute})
	if err != nil {
		t.Fatalf("the holder must refresh its own lease, got %v", err)
	}
	var age float64
	if err := db.QueryRowContext(ctx, `SELECT extract(epoch FROM now() - agentic_send_started_at) FROM thr_threads WHERE organization_id=$1 AND id=$2`, org, th.ID).Scan(&age); err != nil {
		t.Fatal(err)
	}
	if age > 5 {
		t.Fatalf("refresh must restart the lease clock, age is %.0fs", age)
	}
	if _, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, AccountID: account, LeaseID: dbUUID(t, db), Timeout: time.Minute}); !errors.Is(err, ErrLeaseBusy) {
		t.Fatalf("another lease must stay busy, got %v", err)
	}
	if err := svc.ReleaseLease(ctx, ReleaseLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, LeaseID: refreshed.ID}); err != nil {
		t.Fatal(err)
	}
}

// Callers that only hold a message id (deferred publish, edits of a queued
// message) reach it by (organization, id); a wrong thread still misses.
func TestIntegrationMessageAddressedWithoutThread(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPayload(UserView{Text: "hola"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeUser, AccountID: &account, Payload: p}}})
	if err != nil {
		t.Fatal(err)
	}
	id := rows[0].ID
	if got, err := svc.GetMessage(ctx, GetMessage{OrganizationID: org, MessageID: id}); err != nil || got.ThreadID != th.ID {
		t.Fatalf("get without thread = %#v, %v", got, err)
	}
	if _, err := svc.GetMessage(ctx, GetMessage{OrganizationID: org, ThreadID: dbUUID(t, db), MessageID: id}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a wrong thread must miss, got %v", err)
	}
	if got, err := svc.EditUserMessage(ctx, EditUserMessage{OrganizationID: org, MessageID: id, AccountID: account, Text: "editado"}); err != nil {
		t.Fatalf("edit without thread: %v", err)
	} else {
		var v UserView
		if err := got.Payload.DecodeView(&v); err != nil || v.Text != "editado" {
			t.Fatalf("edited view = %#v, %v", v, err)
		}
	}
	if err := svc.DeleteUserMessage(ctx, DeleteUserMessage{OrganizationID: org, MessageID: id, AccountID: account}); err != nil {
		t.Fatalf("delete without thread: %v", err)
	}
}

// Tool output carries invalid UTF-8 and NUL bytes; Postgres rejects both
// (22021 on text, "\u0000" inside jsonb). The service must store them as
// U+FFFD instead of failing the whole append (the bug of PR #320).
func TestIntegrationAppendStoresDirtyToolOutput(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	dirty := "out" + string([]byte{0xc3, 0xe2}) + "\x00end"
	turn := "00000000-0000-0000-0000-00000000aa01"
	callID := "call" + string([]byte{0xff})
	assistantPayload, err := NewPayload(AssistantView{Text: dirty, Calls: []CallView{{ID: callID, Name: "shell_run", Preview: dirty}}}, AssistantLLM{Calls: []CallLLM{{ID: callID, Arguments: []byte(`{"cmd":"x"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	resultPayload := Payload{V: PayloadVersion,
		View: []byte(`{"preview":"ok"}`),
		LLM:  []byte("{\"output\":\"" + "a\\u0000b" + "\xff" + "\"}")}
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{
		{Type: TypeAssistant, TurnID: &turn, Payload: assistantPayload},
		{Type: TypeToolResult, ToolCallID: &callID, Payload: resultPayload},
	}})
	if err != nil {
		t.Fatalf("dirty tool output must be stored, got %v", err)
	}
	var out ToolResultLLM
	if err := rows[1].Payload.DecodeLLM(&out); err != nil {
		t.Fatal(err)
	}
	if out.Output != "a�b�" {
		t.Fatalf("output = %q", out.Output)
	}
	var view AssistantView
	if err := rows[0].Payload.DecodeView(&view); err != nil {
		t.Fatal(err)
	}
	if len(view.Calls) != 1 || view.Calls[0].ID != "call�" || *rows[1].ToolCallID != view.Calls[0].ID {
		t.Fatalf("tool call ids must be cleaned consistently: %#v / %q", view.Calls, *rows[1].ToolCallID)
	}
}

func TestIntegrationAssistantRoundTripsReasoningAndCalls(t *testing.T) {
	svc, db, org, account, agent := integrationService(t)
	th := newThread(t, svc, org, account)
	turn := dbUUID(t, db)
	wantView := AssistantView{Text: "I will inspect both files.", Calls: []CallView{
		{ID: "call-1", Name: "read_file", Preview: "read a.go"},
		{ID: "call-2", Name: "read_file", Preview: "read b.go"},
	}}
	wantLLM := AssistantLLM{Reasoning: "Need both implementations.", ReasoningSignature: "reasoning-signature", Calls: []CallLLM{
		{ID: "call-1", Arguments: json.RawMessage(`{"path":"a.go"}`), ThoughtSignature: "call-signature"},
		{ID: "call-2", Arguments: json.RawMessage(`{"path":"b.go"}`)},
	}}
	payload, err := NewPayload(wantView, wantLLM)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := svc.Append(context.Background(), Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeAssistant, AgentID: &agent, TurnID: &turn, Payload: payload}}})
	if err != nil {
		t.Fatal(err)
	}
	var gotView AssistantView
	var gotLLM AssistantLLM
	if err := rows[0].Payload.DecodeView(&gotView); err != nil {
		t.Fatal(err)
	}
	if err := rows[0].Payload.DecodeLLM(&gotLLM); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotView, wantView) || gotLLM.Reasoning != wantLLM.Reasoning || gotLLM.ReasoningSignature != wantLLM.ReasoningSignature || len(gotLLM.Calls) != len(wantLLM.Calls) {
		t.Fatalf("round trip view=%#v llm=%#v", gotView, gotLLM)
	}
	for i, want := range wantLLM.Calls {
		got := gotLLM.Calls[i]
		if got.ID != want.ID || got.ThoughtSignature != want.ThoughtSignature || gotView.Calls[i].ID != got.ID {
			t.Fatalf("call %d order or metadata changed: view=%#v llm=%#v", i, gotView.Calls[i], got)
		}
		var gotArguments, wantArguments any
		if err := json.Unmarshal(got.Arguments, &gotArguments); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(want.Arguments, &wantArguments); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotArguments, wantArguments) {
			t.Fatalf("call %d arguments changed: %#v != %#v", i, gotArguments, wantArguments)
		}
	}
}

func mustPayloadT(t *testing.T, view any) Payload {
	t.Helper()
	p, err := NewPayload(view, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A client loads the newest page first and walks up with BeforePosition;
// pages must be contiguous, ascending and never overlap.
func TestIntegrationTailPagesBackwards(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 25 {
		p, err := NewPayload(UserView{Text: fmt.Sprint(i)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeUser, AccountID: &account, Payload: p}}}); err != nil {
			t.Fatal(err)
		}
	}
	var got []int64
	before := int64(0)
	for pages := 0; ; pages++ {
		// 25 rows in pages of 10 take 3 pages; a broken cursor would repeat
		// the same page forever, so fail instead of hanging.
		if pages > 5 {
			t.Fatalf("pagination does not advance; positions so far %v", got)
		}
		page, err := svc.Tail(ctx, Tail{OrganizationID: org, ThreadID: th.ID, MaxRows: 10, BeforePosition: before})
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for i := 1; i < len(page); i++ {
			if *page[i].Position <= *page[i-1].Position {
				t.Fatalf("page not ascending: %d then %d", *page[i-1].Position, *page[i].Position)
			}
		}
		var positions []int64
		for _, m := range page {
			positions = append(positions, *m.Position)
		}
		got = append(positions, got...)
		before = *page[0].Position
	}
	if len(got) != 25 || got[0] != 1 || got[24] != 25 {
		t.Fatalf("pages must cover 1..25 once, got %v", got)
	}
}

// A fork leaves its trace on the parent in the same transaction (a forked
// event naming the child and the cut), and a cut at 0 is a child with none of
// the parent's rows that still knows where it came from.
func TestIntegrationForkRecordsTheForkOnTheParent(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	parent := newThread(t, svc, org, account)
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: parent.ID, Messages: []NewMessage{userMessage(t, account), userMessage(t, account)}}); err != nil {
		t.Fatal(err)
	}
	forkedEvents := func() []EventView {
		page, err := svc.List(ctx, List{OrganizationID: org, ThreadID: parent.ID, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		var out []EventView
		for _, m := range page.Messages {
			var v EventView
			if m.Type == TypeEvent && m.Payload.DecodeView(&v) == nil && v.Kind == EventForked {
				out = append(out, v)
			}
		}
		return out
	}
	for i, at := range []int64{1, 0} {
		child, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: parent.ID, AtPosition: at, CreatedBy: &account})
		if err != nil {
			t.Fatalf("fork at %d: %v", at, err)
		}
		if child.ForkedFromThreadID == nil || *child.ForkedFromThreadID != parent.ID || child.ForkedAtPosition == nil || *child.ForkedAtPosition != at {
			t.Fatalf("fork at %d: child = %+v", at, child)
		}
		page, err := svc.List(ctx, List{OrganizationID: org, ThreadID: child.ID, Limit: 50})
		if err != nil || int64(len(page.Messages)) != at {
			t.Fatalf("fork at %d: child history = %d rows (%v), want %d", at, len(page.Messages), err, at)
		}
		rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: child.ID, Messages: []NewMessage{userMessage(t, account)}})
		if err != nil || *rows[0].Position != at+1 {
			t.Fatalf("fork at %d: first own row = %+v (%v), want position %d", at, rows, err, at+1)
		}
		events := forkedEvents()
		if len(events) != i+1 {
			t.Fatalf("fork at %d: parent has %d forked events, want %d", at, len(events), i+1)
		}
		last := events[len(events)-1]
		if last.ToThreadID != child.ID || last.AtPosition == nil || *last.AtPosition != at {
			t.Fatalf("fork at %d: forked event = %+v", at, last)
		}
	}
	if _, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: parent.ID, AtPosition: 99}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("fork past the history: %v, want ErrNotFound", err)
	}
	if n := len(forkedEvents()); n != 2 {
		t.Fatalf("a refused fork must leave no trace, parent has %d forked events", n)
	}
}

func TestIntegrationForkTicketAttachmentDefaultAndOverride(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	originTicket, targetTicket := integrationTickets(t, db, org)
	ctx := context.Background()
	parent, err := svc.CreateThread(ctx, CreateThread{
		OrganizationID: org, Type: ThreadChat, CreatedBy: &account, TicketID: &originTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: parent.ID, Messages: []NewMessage{userMessage(t, account)}}); err != nil {
		t.Fatal(err)
	}

	inherited, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: parent.ID, AtPosition: 1})
	if err != nil {
		t.Fatal(err)
	}
	if inherited.TicketID == nil || *inherited.TicketID != originTicket {
		t.Fatalf("default ticket = %v, want %s", inherited.TicketID, originTicket)
	}

	overridden, err := svc.ForkThread(ctx, ForkThread{
		OrganizationID: org, ThreadID: parent.ID, AtPosition: 1, TargetTicketID: &targetTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	if overridden.TicketID == nil || *overridden.TicketID != targetTicket {
		t.Fatalf("override ticket = %v, want %s", overridden.TicketID, targetTicket)
	}
}

// The mode is derived from the last mode_changed event, and a fork inherits
// its parent's state at the fork point — not what the parent did afterwards.
func TestIntegrationThreadStateIsDerivedFromEvents(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	event := func(v EventView) NewMessage {
		p, err := NewPayload(v, nil)
		if err != nil {
			t.Fatal(err)
		}
		return NewMessage{Type: TypeEvent, Payload: p}
	}
	user := func(text string) NewMessage {
		p, err := NewPayload(UserView{Text: text}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return NewMessage{Type: TypeUser, AccountID: &account, Payload: p}
	}
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	state := func(id string) ThreadState {
		s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: id})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := state(th.ID); s.Mode != "" || s.AgentID != "" {
		t.Fatalf("no events = default state, got %+v", s)
	}
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{
		event(EventView{Kind: EventModeChanged, Mode: "plan"}), user("planifica"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if s := state(th.ID); s.Mode != "plan" {
		t.Fatalf("mode = %q, want plan", s.Mode)
	}
	forkAt := *rows[1].Position
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{
		event(EventView{Kind: EventModeChanged, Mode: "build"}),
		event(EventView{Kind: EventAgentSwitched, ToAgent: "agent-b"}),
	}}); err != nil {
		t.Fatal(err)
	}
	if s := state(th.ID); s.Mode != "build" || s.AgentID != "agent-b" {
		t.Fatalf("latest events must win, got %+v", s)
	}
	fork, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: th.ID, AtPosition: forkAt})
	if err != nil {
		t.Fatal(err)
	}
	if s := state(fork.ID); s.Mode != "plan" || s.AgentID != "" {
		t.Fatalf("a fork inherits the state at its fork point, got %+v", s)
	}
}

// The open turn is the newest published user row, read without loading the
// history; a response with no user row before it opens its own turn.
func TestIntegrationOpenTurnAndOwnTurn(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadSystem})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := NewPayload(AssistantView{Text: "resumen del job"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeAssistant, Payload: summary}}})
	if err != nil {
		t.Fatalf("a response with no turn must be accepted, got %v", err)
	}
	if rows[0].TurnID == nil || *rows[0].TurnID != rows[0].ID {
		t.Fatalf("a response with no turn must open its own, got turn %v for id %s", rows[0].TurnID, rows[0].ID)
	}
	if s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: th.ID}); err != nil || s.OpenTurnID != "" {
		t.Fatalf("no user rows = no open turn, got %+v %v", s, err)
	}
	chat, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	var last string
	for _, text := range []string{"uno", "dos"} {
		p, err := NewPayload(UserView{Text: text}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: chat.ID, Messages: []NewMessage{{Type: TypeUser, AccountID: &account, Payload: p}}})
		if err != nil {
			t.Fatal(err)
		}
		last = r[0].ID
	}
	queued, err := NewPayload(UserView{Text: "encolado"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: chat.ID, Queue: true, Messages: []NewMessage{{Type: TypeUser, AccountID: &account, Payload: queued}}}); err != nil {
		t.Fatal(err)
	}
	if s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: chat.ID}); err != nil || s.OpenTurnID != last {
		t.Fatalf("open turn must be the newest PUBLISHED user row %s, got %+v %v", last, s, err)
	}
}

// The heartbeat needs only the lease id — any replica can send it — and it
// fails with ErrLeaseLost once the lease belongs to someone else.
func TestIntegrationTouchLease(t *testing.T) {
	svc, db, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadDiscussion, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	id := dbUUID(t, db)
	if _, err := svc.AcquireLease(ctx, AcquireLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, AccountID: account, LeaseID: id, Timeout: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE thr_threads SET agentic_send_started_at = now() - interval '50 seconds' WHERE organization_id=$1 AND id=$2`, org, th.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.TouchLease(ctx, TouchLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, LeaseID: id}); err != nil {
		t.Fatalf("touch by the holder: %v", err)
	}
	var age float64
	if err := db.QueryRowContext(ctx, `SELECT extract(epoch FROM now() - agentic_send_started_at) FROM thr_threads WHERE organization_id=$1 AND id=$2`, org, th.ID).Scan(&age); err != nil {
		t.Fatal(err)
	}
	if age > 5 {
		t.Fatalf("touch must restart the lease clock, age %.0fs", age)
	}
	if err := svc.TouchLease(ctx, TouchLease{OrganizationID: org, ThreadID: th.ID, Kind: LeaseAgentic, LeaseID: dbUUID(t, db)}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("touch with a lease that is not held must be ErrLeaseLost, got %v", err)
	}
}

// An interrupt is a row, so any replica sees it: ThreadState exposes the
// position of the newest one for a running turn to compare against.
func TestIntegrationLastInterruptPosition(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: th.ID}); err != nil || s.LastInterruptPosition != 0 {
		t.Fatalf("no interrupts = 0, got %+v %v", s, err)
	}
	user, _ := NewPayload(UserView{Text: "haz algo largo"}, nil)
	interrupt, _ := NewPayload(EventView{Kind: EventInterruptRequested}, nil)
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{
		{Type: TypeUser, AccountID: &account, Payload: user},
		{Type: TypeEvent, Payload: interrupt},
	}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: th.ID})
	if err != nil {
		t.Fatal(err)
	}
	if s.LastInterruptPosition != *rows[1].Position || s.LastInterruptPosition <= *rows[0].Position {
		t.Fatalf("interrupt position = %d, want %d (after the turn's user row %d)", s.LastInterruptPosition, *rows[1].Position, *rows[0].Position)
	}
}

// A turn runs from its user row until a turn_ended for it; the open turn
// stays the same afterwards (late agent rows still belong to it). A fork cut
// before the parent's turn_ended keeps that turn running in the fork.
func TestIntegrationRunningTurnEndsWithTurnEnded(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	state := func(id string) ThreadState {
		s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: id})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	ended := func(turn string) NewMessage {
		p, err := NewPayload(EventView{Kind: EventTurnEnded, Status: TurnCompleted, StopReason: "DONE"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return NewMessage{Type: TypeEvent, TurnID: &turn, Payload: p}
	}
	if s := state(th.ID); s.RunningTurnID != "" {
		t.Fatalf("empty thread runs nothing, got %+v", s)
	}
	first, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	turn := first[0].ID
	if s := state(th.ID); s.RunningTurnID != turn {
		t.Fatalf("running = %q, want %s", s.RunningTurnID, turn)
	}
	forkAt := *first[0].Position
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{ended(turn)}}); err != nil {
		t.Fatal(err)
	}
	if s := state(th.ID); s.RunningTurnID != "" || s.OpenTurnID != turn {
		t.Fatalf("after turn_ended: %+v, want open %s and nothing running", s, turn)
	}
	fork, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: th.ID, AtPosition: forkAt})
	if err != nil {
		t.Fatal(err)
	}
	if s := state(fork.ID); s.RunningTurnID != turn {
		t.Fatalf("fork cut mid-turn: running = %q, want %s (the parent's turn_ended is past the cut)", s.RunningTurnID, turn)
	}
	next, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	if s := state(th.ID); s.RunningTurnID != next[0].ID {
		t.Fatalf("a new user row runs a new turn, got %+v", s)
	}
}

// A DISCUSSION comment opens no turn by itself: only an agent answering it
// does. Without this a plain human comment looked like a turn running forever
// and naoki-app locked every other member's composer (e2e E8).
func TestIntegrationDiscussionCommentRunsOnlyOnceAnAgentAnswers(t *testing.T) {
	svc, _, org, account, agent := integrationService(t)
	ctx := context.Background()
	th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadDiscussion, CreatedBy: &account, Members: []string{account}})
	if err != nil {
		t.Skipf("cannot create a DISCUSSION thread here: %v", err)
	}
	state := func() ThreadState {
		s, err := svc.ThreadState(ctx, GetThread{OrganizationID: org, ThreadID: th.ID})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	rows, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	comment := rows[0].ID
	if s := state(); s.OpenTurnID != comment || s.RunningTurnID != "" {
		t.Fatalf("plain comment: %+v, want it open (rows attach to it) but not running", s)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{assistantMessage(t, agent, comment)}}); err != nil {
		t.Fatal(err)
	}
	if s := state(); s.RunningTurnID != comment {
		t.Fatalf("after the agent answered: running = %q, want %s", s.RunningTurnID, comment)
	}
	p, err := NewPayload(EventView{Kind: EventTurnEnded, Status: TurnCompleted, StopReason: "DONE"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: th.ID, Messages: []NewMessage{{Type: TypeEvent, TurnID: &comment, Payload: p}}}); err != nil {
		t.Fatal(err)
	}
	if s := state(); s.RunningTurnID != "" {
		t.Fatalf("after turn_ended: running = %q, want none", s.RunningTurnID)
	}
}

// The newest state event of each thread wins; a fork sees its parent's state
// up to the fork point, a thread without one and a thread of another
// organization are absent.
func TestIntegrationLatestEventsPerThreadAcrossLineage(t *testing.T) {
	svc, _, org, account, _ := integrationService(t)
	_, _, otherOrg, otherAccount, _ := integrationService(t)
	ctx := context.Background()
	state := func(summary string) NewMessage {
		p, err := NewPayload(EventView{Kind: EventState, State: &StateView{Summary: summary}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return NewMessage{Type: TypeEvent, Payload: p}
	}
	newThread := func(org, account string) Thread {
		th, err := svc.CreateThread(ctx, CreateThread{OrganizationID: org, Type: ThreadChat, Members: []string{account}})
		if err != nil {
			t.Fatal(err)
		}
		return th
	}
	a, b, empty := newThread(org, account), newThread(org, account), newThread(org, account)
	foreign := newThread(otherOrg, otherAccount)
	first, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: a.ID, Messages: []NewMessage{state("a1"), userMessage(t, account)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: a.ID, Messages: []NewMessage{state("a2")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: org, ThreadID: b.ID, Messages: []NewMessage{state("b1")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Append(ctx, Append{OrganizationID: otherOrg, ThreadID: foreign.ID, Messages: []NewMessage{state("foreign")}}); err != nil {
		t.Fatal(err)
	}
	fork, err := svc.ForkThread(ctx, ForkThread{OrganizationID: org, ThreadID: a.ID, AtPosition: *first[1].Position})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.LatestEvents(ctx, LatestEvents{OrganizationID: org, Kind: EventState,
		ThreadIDs: []string{a.ID, b.ID, empty.ID, foreign.ID, fork.ID}})
	if err != nil {
		t.Fatal(err)
	}
	summary := func(id string) string {
		m, ok := got[id]
		if !ok {
			return ""
		}
		var v EventView
		if err := m.Payload.DecodeView(&v); err != nil {
			t.Fatal(err)
		}
		return v.State.Summary
	}
	if summary(a.ID) != "a2" || summary(b.ID) != "b1" || summary(fork.ID) != "a1" {
		t.Fatalf("latest states = a:%q b:%q fork:%q", summary(a.ID), summary(b.ID), summary(fork.ID))
	}
	if _, ok := got[empty.ID]; ok {
		t.Fatal("a thread without a state must be absent")
	}
	if _, ok := got[foreign.ID]; ok {
		t.Fatal("a thread of another organization must be absent")
	}
}
