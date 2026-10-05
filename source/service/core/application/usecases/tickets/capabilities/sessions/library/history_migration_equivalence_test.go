//go:build historygolden && integration

package library_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"naokiagents/service/core/application/services/sessions/turngate"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	chatrepo "naokiagents/service/adapters/repositories/chatrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/agentloop/history"
	"naokiagents/service/core/application/services/currentorganization"
	chatsend "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	chatlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	agenticlib "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	pgclient "naokiagents/service/infrastructure/postgresql"
	"naokiagents/services/conversations"
	conversationspg "naokiagents/services/conversations/postgres"

	"github.com/lib/pq"
)

// HISTORY_MIGRATION_ADMIN_URL points at a disposable Postgres (Supabase image)
// where the test may drop and create the database named by
// HISTORY_MIGRATION_DATABASE (default l8). Without it the test is skipped:
// it recreates a database and must never run against a shared one.
func migrationTestURLs(t *testing.T) (admin, db, name string) {
	t.Helper()
	admin = os.Getenv("HISTORY_MIGRATION_ADMIN_URL")
	if admin == "" {
		t.Skip("HISTORY_MIGRATION_ADMIN_URL not set (e.g. postgres://postgres:postgres@localhost:15432/postgres?sslmode=disable)")
	}
	name = os.Getenv("HISTORY_MIGRATION_DATABASE")
	if name == "" {
		name = "l8"
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("parse HISTORY_MIGRATION_ADMIN_URL: %v", err)
	}
	u.Path = "/" + name
	return admin, u.String(), name
}

// TestHistoryMigratedLoaderEquivalence seeds the old schema, runs the flat
// messages migration, then checks the three real runtime paths against the
// existing history goldens through conversationspg and the legacy bridges.
func TestHistoryMigratedLoaderEquivalence(t *testing.T) {
	root := historyGoldenRoot(t)
	fixtures := loadHistoryFixtures(t, root)
	db := recreateLegacyHistoryDatabase(t)
	defer db.Close()
	seedLegacyHistoryFixtures(t, db, fixtures)
	applyFlatMessagesMigration(t, db)

	for _, fixture := range fixtures {
		t.Run(fixture.Thread.ID, func(t *testing.T) {
			got := acceptInterruptedTurnNotes(t, db, fixture, realMigratedHistory(t, db, fixture))
			actual, err := marshalHistory(got)
			if err != nil {
				t.Fatalf("marshal migrated history: %v", err)
			}
			expected := migratedGolden(t, root, fixture)
			if string(actual) != string(expected) {
				t.Fatalf("migrated history differs from the current golden:\n%s", lineDiff(expected, actual))
			}
		})
	}
}

func realMigratedHistory(t *testing.T, db *sql.DB, fixture historyFixture) []output.LLMMessage {
	t.Helper()
	ctx := context.Background()
	service := conversationspg.New(db)
	org := currentorganization.New(fixture.Thread.OrganizationID)
	attachments := fixtureAttachmentService(fixture)
	maxRows := max(1, len(fixture.Messages)+4)

	switch fixture.Path {
	case "chat":
		repository := chatrepo.NewRepository(org, service)
		loop := &migrationCaptureLoop{}
		uc := chatsend.NewUseCase(
			repository,
			historyPort{service},
			loop,
			migrationLLM{},
			migrationAssistantReads{},
			nil,
			nil,
			nil,
			migrationAttachments{fixtureAttachments: attachments},
			turngate.NewService(),
			chatsend.Options{DefaultModel: "mock/historygolden-no-vision", MaxMessages: maxRows},
		)
		accountID := ""
		if fixture.Thread.CreatedBy != nil {
			accountID = *fixture.Thread.CreatedBy
		}
		const probe = "history migration runtime probe"
		response, err := uc.Execute(ctx, chatsend.Command{
			AccountID: accountID, ConversationID: fixture.Thread.ID, Content: probe,
		})
		if err != nil {
			t.Fatalf("chat Execute/prepareRun: %v", err)
		}
		chatlib.Drain(response.Events)
		got := slices.Clone([]output.LLMMessage(loop.history))
		if len(got) == 0 || got[0].Role != output.LLMRoleSystem {
			t.Fatalf("chat prepareRun did not prepend its system prompt: %#v", got)
		}
		got = got[1:]
		got = slices.DeleteFunc(got, func(message output.LLMMessage) bool {
			return message.Role == output.LLMRoleUser && message.Content == probe
		})
		return got

	case "session":
		repository := ticketrepo.NewRepository(pgclient.New(db), org, service)
		before := migratedMessageCount(t, db, fixture.Thread.OrganizationID, fixture.Thread.ID)
		if _, _, err := repository.ListMessages(ctx, fixture.Thread.ID, 0, maxRows); err != nil {
			t.Fatalf("session legacy bridge ListMessages: %v", err)
		}
		threadID := fixture.Thread.ID
		prepared, err := (sessionlib.Runtime{
			Tickets: repository, Conversations: historyPort{service}, Attachments: attachments,
			MaxMessages: maxRows,
		}).PrepareHistory(ctx, "historygolden-no-vision", &ticket.Ticket{
			ID: "golden-ticket", OrganizationID: fixture.Thread.OrganizationID,
		}, &ticket.SessionState{ChatThreadID: &threadID})
		if err != nil {
			t.Fatalf("session Runtime.PrepareHistory: %v", err)
		}
		if len(prepared.History) == 0 || prepared.History[0].Role != output.LLMRoleSystem {
			t.Fatalf("session runtime did not prepend its system prompt: %#v", prepared.History)
		}
		if after := migratedMessageCount(t, db, fixture.Thread.OrganizationID, fixture.Thread.ID); after != before {
			t.Fatalf("PrepareHistory persisted a repair: message count %d -> %d", before, after)
		}
		return prepared.History[1:]

	case "agentic":
		repository := ticketrepo.NewRepository(pgclient.New(db), org, service)
		if _, _, err := repository.ListMessages(ctx, fixture.Thread.ID, 0, maxRows); err != nil {
			t.Fatalf("agentic legacy bridge ListMessages: %v", err)
		}
		prepared, err := (agenticlib.Runtime{
			Tickets: repository, Conversations: historyPort{service}, Trackers: fixtureTrackers{}, Attachments: attachments,
			MaxMessages: maxRows,
			ResolveSystem: func(context.Context, string, string, []string, *ticket.Ticket) (string, error) {
				return "agentic golden system prompt", nil
			},
		}).PrepareTurn(ctx, &ticket.Ticket{OrganizationID: fixture.Thread.OrganizationID}, &organization.Agent{ID: "golden-agent"}, fixture.Thread.ID, "historygolden-no-vision")
		if err != nil {
			t.Fatalf("agentic Runtime.PrepareTurn: %v", err)
		}
		if len(prepared.History) == 0 || prepared.History[0].Role != output.LLMRoleSystem {
			t.Fatalf("agentic runtime did not prepend its system prompt: %#v", prepared.History)
		}
		return prepared.History[1:]
	default:
		t.Fatalf("unknown fixture path %q", fixture.Path)
		return nil
	}
}

func migratedMessageCount(t *testing.T, db *sql.DB, organizationID, threadID string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM thr_messages WHERE organization_id = $1 AND thread_id = $2`, organizationID, threadID).Scan(&count); err != nil {
		t.Fatalf("count migrated messages: %v", err)
	}
	return count
}

type migrationCaptureLoop struct{ history agentloop.Conversation }

func (l *migrationCaptureLoop) Run(_ context.Context, input agentloop.RunInput) (agentloop.RunResult, error) {
	l.history = slices.Clone(input.Conversation)
	return agentloop.RunResult{StopReason: agentloop.StopDone}, nil
}

type migrationAssistantReads struct{}

func (migrationAssistantReads) Tools() []agentloop.Tool { return nil }

type migrationAttachments struct{ fixtureAttachments }

func (m migrationAttachments) ApplyToUserMessage(ctx context.Context, message *output.LLMMessage, attachments []thread.MessageAttachment, _ string) error {
	return m.fixtureAttachments.ApplyToUserMessage(ctx, message, attachments, "historygolden-no-vision")
}

type migrationLLM struct{}

func (migrationLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (migrationLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{FinishReason: output.FinishStop}, nil
}
func (migrationLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (migrationLLM) PreflightModel(string) error           { return nil }

var _ interfaces.AssistantReadsService = migrationAssistantReads{}

func loadHistoryFixtures(t *testing.T, root string) []historyFixture {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "input"))
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	fixtures := make([]historyFixture, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		fixtures = append(fixtures, readHistoryFixture(t, filepath.Join(root, "input", entry.Name())))
	}
	slices.SortFunc(fixtures, func(a, b historyFixture) int { return strings.Compare(a.Thread.ID, b.Thread.ID) })
	return fixtures
}

func recreateLegacyHistoryDatabase(t *testing.T) *sql.DB {
	t.Helper()
	adminURL, dbURL, dbName := migrationTestURLs(t)
	admin, err := sql.Open("postgres", adminURL)
	if err != nil {
		t.Fatalf("open migration-test admin database: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec("DROP DATABASE IF EXISTS " + pq.QuoteIdentifier(dbName) + " WITH (FORCE)"); err != nil {
		t.Fatalf("drop l8 database: %v", err)
	}
	if _, err := admin.Exec("CREATE DATABASE " + pq.QuoteIdentifier(dbName)); err != nil {
		t.Fatalf("create l8 database: %v", err)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open l8 database: %v", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		t.Fatalf("ping l8 database: %v", err)
	}
	if _, err := db.Exec(legacyMigrationStubs); err != nil {
		_ = db.Close()
		t.Fatalf("create migration stubs: %v", err)
	}
	for _, path := range legacyMigrationPaths(t) {
		sqlText, err := os.ReadFile(path)
		if err != nil {
			_ = db.Close()
			t.Fatalf("read legacy migration %s: %v", path, err)
		}
		if _, err := db.Exec(string(sqlText)); err != nil {
			_ = db.Close()
			t.Fatalf("apply legacy migration %s: %v", filepath.Base(path), err)
		}
	}
	return db
}

func legacyMigrationPaths(t *testing.T) []string {
	t.Helper()
	root := repositoryRoot(t)
	paths, err := filepath.Glob(filepath.Join(root, "supabase", "migrations", "*.sql"))
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	flat := filepath.Join(root, "supabase", "migrations", "20261003000000_conversations_flat_messages.sql")
	paths = slices.DeleteFunc(paths, func(path string) bool { return path == flat })
	slices.Sort(paths)
	return paths
}

func applyFlatMessagesMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	path := filepath.Join(repositoryRoot(t), "supabase", "migrations", "20261003000000_conversations_flat_messages.sql")
	sqlText, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read flat messages migration: %v", err)
	}
	if _, err := db.Exec(string(sqlText)); err != nil {
		t.Fatalf("apply flat messages migration: %v", err)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "supabase", "migrations")); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root")
		}
		dir = parent
	}
}

func seedLegacyHistoryFixtures(t *testing.T, db *sql.DB, fixtures []historyFixture) {
	t.Helper()
	orgs := map[string]bool{}
	accounts := map[string]bool{}
	agents := map[string]bool{}
	for _, fixture := range fixtures {
		orgs[fixture.Thread.OrganizationID] = true
		if fixture.Thread.CreatedBy != nil {
			accounts[*fixture.Thread.CreatedBy] = true
		}
		if fixture.Thread.AssignedAgentID != nil {
			agents[*fixture.Thread.AssignedAgentID] = true
		}
		for _, row := range fixture.Messages {
			if row.AccountID != nil {
				accounts[*row.AccountID] = true
			}
			if row.AgentID != nil {
				agents[*row.AgentID] = true
			}
		}
	}
	for id := range accounts {
		if _, err := db.Exec(`INSERT INTO idn_accounts (id, rid, name) VALUES ($1, $1, $2)`, id, "history-golden"); err != nil {
			t.Fatalf("insert account %s: %v", id, err)
		}
	}
	for id := range orgs {
		creator := firstFixtureAccount(fixtures, id)
		if _, err := db.Exec(`INSERT INTO org_organizations (id, name, namespace, creator_account_id) VALUES ($1, $2, $3, $4)`, id, "history golden", "history-golden-"+strings.ReplaceAll(id, "-", ""), creator); err != nil {
			t.Fatalf("insert organization %s: %v", id, err)
		}
	}
	for id := range agents {
		for orgID := range orgs {
			if _, err := db.Exec(`INSERT INTO org_agents (organization_id, id, name) VALUES ($1, $2, $3)`, orgID, id, "history-golden-agent-"+id); err != nil {
				t.Fatalf("insert agent %s: %v", id, err)
			}
		}
	}

	for _, fixture := range fixtures {
		seedLegacyHistoryFixture(t, db, fixture)
	}
}

func firstFixtureAccount(fixtures []historyFixture, orgID string) string {
	for _, fixture := range fixtures {
		if fixture.Thread.OrganizationID == orgID && fixture.Thread.CreatedBy != nil {
			return *fixture.Thread.CreatedBy
		}
	}
	return ""
}

func seedLegacyHistoryFixture(t *testing.T, db *sql.DB, fixture historyFixture) {
	t.Helper()
	thread := fixture.Thread
	if _, err := db.Exec(`INSERT INTO thr_threads (organization_id, id, type, title, created_by, created_at, updated_at, archived_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, thread.OrganizationID, thread.ID, thread.Type, thread.Title, thread.CreatedBy, thread.CreatedAt, thread.UpdatedAt, thread.ArchivedAt); err != nil {
		t.Fatalf("insert thread %s: %v", thread.ID, err)
	}
	for _, row := range fixture.Messages {
		if _, err := db.Exec(`INSERT INTO thr_messages (
organization_id,id,thread_id,parent_message_id,account_id,agent_id,author,message,kind,llm_content,tool_call_id,tool_name,significance,created_at,position,interrupted,chat_role,chat_content,published_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
			row.OrganizationID, row.ID, row.ThreadID, row.ParentMessageID, row.AccountID, row.AgentID, row.Author, row.Message, row.Kind, row.LLMContent, row.ToolCallID, row.ToolName, row.Significance, row.CreatedAt, row.Position, row.Interrupted, row.ChatRole, nullableJSON(row.ChatContent), row.PublishedAt); err != nil {
			t.Fatalf("insert message %s: %v", row.ID, err)
		}
	}
	for _, call := range fixture.ToolCalls {
		if _, err := db.Exec(`INSERT INTO thr_message_tool_calls (organization_id,message_id,tool_call_id,name,arguments,human_preview,position,thought_signature) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, call.OrganizationID, call.MessageID, call.ToolCallID, call.Name, call.Arguments, call.HumanPreview, call.Position, call.ThoughtSignature); err != nil {
			t.Fatalf("insert tool call %s: %v", call.ToolCallID, err)
		}
	}
	seedLegacyAttachments(t, db, fixture)
}

func nullableJSON(value json.RawMessage) any {
	if len(value) == 0 || string(value) == "null" {
		return nil
	}
	return []byte(value)
}

func seedLegacyAttachments(t *testing.T, db *sql.DB, fixture historyFixture) {
	t.Helper()
	if len(fixture.Attachments) == 0 {
		return
	}
	bucketID := fixture.Thread.OrganizationID[:35] + "f"
	if _, err := db.Exec(`INSERT INTO stg_buckets (id, scope_kind, organization_id, storage_name) VALUES ($1, 'ORGANIZATION', $2, $3) ON CONFLICT DO NOTHING`, bucketID, fixture.Thread.OrganizationID, "org_"+fixture.Thread.OrganizationID); err != nil {
		t.Fatalf("insert attachment bucket: %v", err)
	}
	for _, attachment := range fixture.Attachments {
		if _, err := db.Exec(`INSERT INTO stg_objects (id, bucket_id, organization_id, object_key, content_type, size_bytes) VALUES ($1, (SELECT id FROM stg_buckets WHERE organization_id = $2), $2, $3, 'image/png', 1)`, attachment.ObjectID, attachment.OrganizationID, "history-golden/"+attachment.ObjectID); err != nil {
			t.Fatalf("insert attachment object %s: %v", attachment.ObjectID, err)
		}
		if _, err := db.Exec(`INSERT INTO thr_message_attachments (id, organization_id, message_id, object_id, purpose, position, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`, attachment.ID, attachment.OrganizationID, attachment.MessageID, attachment.ObjectID, attachment.Purpose, attachment.Position, attachment.CreatedAt); err != nil {
			t.Fatalf("insert attachment %s: %v", attachment.ID, err)
		}
	}
}

func migratedRows(t *testing.T, db *sql.DB, organizationID, threadID string) []conversations.Message {
	t.Helper()
	rows, err := db.Query(`SELECT organization_id::text, id::text, thread_id::text, position, published_at, type, account_id::text, agent_id::text, turn_id::text, tool_call_id, payload, redacted_at, created_at FROM thr_messages WHERE organization_id = $1 AND thread_id = $2 AND position IS NOT NULL ORDER BY position`, organizationID, threadID)
	if err != nil {
		t.Fatalf("select migrated rows: %v", err)
	}
	defer rows.Close()
	var out []conversations.Message
	for rows.Next() {
		var row conversations.Message
		var position sql.NullInt64
		var publishedAt sql.NullTime
		var accountID, agentID, turnID, toolCallID sql.NullString
		var payload []byte
		var redactedAt sql.NullTime
		if err := rows.Scan(&row.OrganizationID, &row.ID, &row.ThreadID, &position, &publishedAt, &row.Type, &accountID, &agentID, &turnID, &toolCallID, &payload, &redactedAt, &row.CreatedAt); err != nil {
			t.Fatalf("scan migrated row: %v", err)
		}
		row.Position = nullableInt64(position)
		row.PublishedAt = nullableTime(publishedAt)
		row.AccountID = nullableString(accountID)
		row.AgentID = nullableString(agentID)
		row.TurnID = nullableString(turnID)
		row.ToolCallID = nullableString(toolCallID)
		row.RedactedAt = nullableTime(redactedAt)
		if err := json.Unmarshal(payload, &row.Payload); err != nil {
			t.Fatalf("decode migrated payload: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate migrated rows: %v", err)
	}
	return out
}

func nullableInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func migratedGolden(t *testing.T, root string, fixture historyFixture) []byte {
	t.Helper()
	path := filepath.Join(root, "golden", fixture.Thread.ID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var expected []canonicalMessage
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	// The current session and agentic builders prepend a live system prompt;
	// it is not a persisted row and therefore belongs to their callers, not this loader.
	if (fixture.Path == "session" && !fixture.HistoryOnly) || fixture.Path == "agentic" {
		expected = expected[1:]
	}
	for i := range expected {
		if _, ok := legacyMissingToolResults[expected[i].Content]; ok {
			t.Logf("accepted difference: synthetic tool result for %s is normalized to the unified history.MissingToolResult", expected[i].Role)
			expected[i].Content = history.MissingToolResult
		}
	}
	data, err = json.MarshalIndent(expected, "", "  ")
	if err != nil {
		t.Fatalf("marshal normalized golden: %v", err)
	}
	return append(data, '\n')
}

// acceptInterruptedTurnNotes drops history.InterruptedTurnNote from the loader's
// output: the old builders never told the model a turn was stopped, the
// unified loader does (as Claude Code and Codex do). Its placement is covered
// by the loader's own tests; here it may only appear in a thread that has an
// interrupted turn.
func acceptInterruptedTurnNotes(t *testing.T, db *sql.DB, fixture historyFixture, got []output.LLMMessage) []output.LLMMessage {
	t.Helper()
	out := got[:0:0]
	notes := 0
	for _, m := range got {
		if m.Role == output.LLMRoleUser && m.Content == history.InterruptedTurnNote {
			notes++
			continue
		}
		out = append(out, m)
	}
	if notes == 0 {
		return out
	}
	var interrupted int
	if err := db.QueryRow(`SELECT count(*) FROM thr_messages WHERE thread_id = $1 AND type = 'event'
		AND payload->'view'->>'kind' = 'turn_ended' AND payload->'view'->>'status' = 'interrupted'`, fixture.Thread.ID).Scan(&interrupted); err != nil {
		t.Fatalf("count interrupted turns: %v", err)
	}
	if interrupted == 0 {
		t.Fatalf("%d interrupted-turn notes in a thread with no interrupted turn", notes)
	}
	t.Logf("accepted difference: %d interrupted-turn note(s) for %d interrupted turn(s)", notes, interrupted)
	return out
}

var legacyMissingToolResults = map[string]struct{}{
	`{"ok":false,"error":"missing tool result in chat history (interrupted turn)"}`:    {},
	`{"ok":false,"error":"missing tool result in session history (interrupted turn)"}`: {},
}

const legacyMigrationStubs = `
CREATE SCHEMA IF NOT EXISTS storage; CREATE SCHEMA IF NOT EXISTS auth; CREATE SCHEMA IF NOT EXISTS extensions;
CREATE TABLE IF NOT EXISTS storage.buckets (id TEXT PRIMARY KEY, name TEXT, public BOOLEAN, file_size_limit BIGINT, allowed_mime_types TEXT[], created_at TIMESTAMPTZ DEFAULT now(), updated_at TIMESTAMPTZ DEFAULT now(), owner UUID);
CREATE TABLE IF NOT EXISTS auth.users (id UUID PRIMARY KEY, email TEXT);
CREATE OR REPLACE FUNCTION auth.uid() RETURNS UUID LANGUAGE sql STABLE AS $$ SELECT NULL::uuid $$;
CREATE SCHEMA IF NOT EXISTS realtime;
CREATE TABLE IF NOT EXISTS realtime.messages (id BIGSERIAL PRIMARY KEY, topic TEXT, extension TEXT, payload JSONB, event TEXT, private BOOLEAN, inserted_at TIMESTAMPTZ DEFAULT now());
ALTER TABLE realtime.messages ENABLE ROW LEVEL SECURITY;
CREATE OR REPLACE FUNCTION realtime.topic() RETURNS TEXT LANGUAGE sql STABLE AS $$ SELECT ''::text $$;
`

// historyPort is the composition root's conversationHistory, reproduced here so
// the equivalence runs the same path production wires: the conversations
// service for rows, the agent loop's builder for provider messages.
type historyPort struct{ conversations.Conversations }

func (h historyPort) BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return history.Build(ctx, rows, history.Options{Attachments: opts.Attachments, Model: opts.Model, IncludeReasoning: opts.IncludeReasoning})
}
