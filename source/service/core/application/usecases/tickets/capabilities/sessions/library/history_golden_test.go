//go:build historygolden

package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/messageattachments"
	chatlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

var updateHistoryGolden = flag.Bool("update", false, "rewrite history golden files")

// TestHistoryGolden freezes the LLM history produced from raw thr_* rows.
// It intentionally keeps the row shape here instead of sharing persistence
// structs: the Postgres scan helpers are package-private and require sql.Rows.
func TestHistoryGolden(t *testing.T) {
	root := historyGoldenRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "input"))
	if err != nil {
		t.Fatalf("read history golden fixtures: %v", err)
	}

	seenPaths := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		t.Run(name, func(t *testing.T) {
			fixture := readHistoryFixture(t, filepath.Join(root, "input", entry.Name()))
			if fixture.Thread.ID != name {
				t.Fatalf("fixture thread id %q does not match filename %q", fixture.Thread.ID, name)
			}
			seenPaths[fixture.Path] = true

			messages := buildHistory(t, fixture)
			actual, err := marshalHistory(messages)
			if err != nil {
				t.Fatalf("marshal history: %v", err)
			}
			goldenPath := filepath.Join(root, "golden", entry.Name())
			if *updateHistoryGolden {
				if err := os.WriteFile(goldenPath, actual, 0o644); err != nil {
					t.Fatalf("write golden %s: %v", goldenPath, err)
				}
				return
			}
			expected, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden %s: %v (run with -update)", goldenPath, err)
			}
			if string(expected) != string(actual) {
				t.Fatalf("history golden mismatch in %s (-update to accept):\n%s", goldenPath, lineDiff(expected, actual))
			}
		})
	}
	for _, path := range []string{"chat", "session", "agentic"} {
		if !seenPaths[path] {
			t.Errorf("missing synthetic fixture for path %q", path)
		}
	}
}

type historyFixture struct {
	Thread threadRow `json:"thread"`
	Path   string    `json:"path"`
	// HistoryOnly omits the caller-owned runtime system prompt from a session
	// golden. It keeps these fixtures focused on persisted history rows.
	HistoryOnly bool            `json:"history_only"`
	Messages    []messageRow    `json:"messages"`
	ToolCalls   []toolCallRow   `json:"tool_calls"`
	Attachments []attachmentRow `json:"attachments"`
}

// threadRow and messageRow mirror the columns in thr_threads and thr_messages.
// Nullable columns use pointers, matching database/sql's NULL distinctions.
type threadRow struct {
	OrganizationID       string     `json:"organization_id"`
	ID                   string     `json:"id"`
	Type                 string     `json:"type"`
	Title                *string    `json:"title"`
	CreatedBy            *string    `json:"created_by"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	ArchivedAt           *time.Time `json:"archived_at"`
	CurrentSendID        *string    `json:"current_send_id"`
	CurrentSendAccountID *string    `json:"current_send_account_id"`
	CurrentSendStartedAt *time.Time `json:"current_send_started_at"`
	AgenticSendID        *string    `json:"agentic_send_id"`
	AgenticSendAccountID *string    `json:"agentic_send_account_id"`
	AgenticSendStartedAt *time.Time `json:"agentic_send_started_at"`
	Name                 *string    `json:"name"`
	AssignedAgentID      *string    `json:"assigned_agent_id"`
}

type messageRow struct {
	OrganizationID  string          `json:"organization_id"`
	ID              string          `json:"id"`
	ThreadID        string          `json:"thread_id"`
	ParentMessageID *string         `json:"parent_message_id"`
	AccountID       *string         `json:"account_id"`
	AgentID         *string         `json:"agent_id"`
	Author          string          `json:"author"`
	Message         string          `json:"message"`
	Kind            string          `json:"kind"`
	LLMContent      *string         `json:"llm_content"`
	ToolCallID      *string         `json:"tool_call_id"`
	ToolName        *string         `json:"tool_name"`
	Significance    string          `json:"significance"`
	CreatedAt       time.Time       `json:"created_at"`
	Position        *int64          `json:"position"`
	Interrupted     bool            `json:"interrupted"`
	ChatRole        *string         `json:"chat_role"`
	ChatContent     json.RawMessage `json:"chat_content"`
	PublishedAt     *time.Time      `json:"published_at"`
}

type toolCallRow struct {
	OrganizationID   string `json:"organization_id"`
	MessageID        string `json:"message_id"`
	ToolCallID       string `json:"tool_call_id"`
	Name             string `json:"name"`
	Arguments        string `json:"arguments"`
	HumanPreview     string `json:"human_preview"`
	Position         int    `json:"position"`
	ThoughtSignature string `json:"thought_signature"`
}

type attachmentRow struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	MessageID      string    `json:"message_id"`
	ObjectID       string    `json:"object_id"`
	Purpose        string    `json:"purpose"`
	Position       int       `json:"position"`
	CreatedAt      time.Time `json:"created_at"`
}

func readHistoryFixture(t *testing.T, path string) historyFixture {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture historyFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return fixture
}

func buildHistory(t *testing.T, fixture historyFixture) []output.LLMMessage {
	t.Helper()
	switch fixture.Path {
	case "chat":
		rows := chatRows(t, fixture)
		attachments := fixtureAttachmentService(fixture)
		// This is the same history+repair sequence used by chat's prepareRun.
		history, err := chatlib.MessagesToLLM(context.Background(), rows, attachments, "historygolden-no-vision")
		if err != nil {
			t.Fatalf("build chat history: %v", err)
		}
		return chatlib.RepairToolHistory(chatlib.TruncateByTokens(history, 0))
	case "session":
		rows := ticketRows(fixture)
		attachments := fixtureAttachmentService(fixture)
		historyRows, err := sessionlib.MessagesToLLM(context.Background(), rows, attachments, "historygolden-no-vision")
		if err != nil {
			t.Fatalf("build session history: %v", err)
		}
		historyRows = sessionlib.RepairToolHistory(sessionlib.TruncateByTokens(historyRows, 0))
		if fixture.HistoryOnly {
			return historyRows
		}
		return append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: sessionlib.BuildSystemPrompt(nil, "")}}, historyRows...)
	case "agentic":
		rows := ticketRows(fixture)
		attachments := fixtureAttachmentService(fixture)
		historyRows, err := sessionlib.MessagesToLLM(context.Background(), rows, attachments, "historygolden-no-vision")
		if err != nil {
			t.Fatalf("build agentic history: %v", err)
		}
		historyRows = sessionlib.RepairToolHistory(sessionlib.TruncateByTokens(historyRows, 0))
		return append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: "agentic golden system prompt"}}, historyRows...)
	default:
		t.Fatalf("unknown fixture path %q", fixture.Path)
		return nil
	}
}

// chatRows replicates chatrepository/postgresql.ListMessages + scanMessage as
// send_message_execute calls it (cursor 0): only ASSISTANT threads, only rows
// with position > 0, ordered by position. A NULL chat_role fails the real scan
// (it scans into a string), so it fails here too instead of being skipped.
// The production scanner cannot be reused without sql.Rows.
func chatRows(t *testing.T, fixture historyFixture) []chat.Message {
	t.Helper()
	if fixture.Thread.Type != "ASSISTANT" {
		t.Fatalf("chat path reads only ASSISTANT threads, fixture is %q", fixture.Thread.Type)
	}
	rows := slices.Clone(fixture.Messages)
	slices.SortFunc(rows, func(a, b messageRow) int {
		return cmpInt64(nullablePosition(a.Position), nullablePosition(b.Position))
	})
	out := make([]chat.Message, 0, len(rows))
	for _, row := range rows {
		if nullablePosition(row.Position) <= 0 {
			continue
		}
		if row.ChatRole == nil {
			t.Fatalf("message %s: NULL chat_role fails the production chat scan", row.ID)
		}
		out = append(out, chat.Message{
			ID:             row.ID,
			OrganizationID: row.OrganizationID,
			ConversationID: row.ThreadID,
			Position:       nullablePosition(row.Position),
			Role:           chat.Role(*row.ChatRole),
			AccountID:      row.AccountID,
			Content:        append(json.RawMessage(nil), row.ChatContent...),
			CreatedAt:      row.CreatedAt,
			Interrupted:    row.Interrupted,
		})
	}
	return out
}

// ticketRows replicates ticketrepository/postgresql's optional-column mapping,
// message ordering, and tool-call hydration. Those helpers are private and tied
// to sql.Rows, so their field mapping is deliberately reproduced here.
func ticketRows(fixture historyFixture) []ticket.Message {
	rows := slices.Clone(fixture.Messages)
	slices.SortFunc(rows, func(a, b messageRow) int {
		if a.PublishedAt == nil && b.PublishedAt == nil {
			return strings.Compare(a.ID, b.ID)
		}
		if a.PublishedAt == nil {
			return 1
		}
		if b.PublishedAt == nil {
			return -1
		}
		if c := a.PublishedAt.Compare(*b.PublishedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	calls := slices.Clone(fixture.ToolCalls)
	slices.SortFunc(calls, func(a, b toolCallRow) int {
		if c := strings.Compare(a.MessageID, b.MessageID); c != 0 {
			return c
		}
		if c := a.Position - b.Position; c != 0 {
			return c
		}
		return strings.Compare(a.ToolCallID, b.ToolCallID)
	})
	byMessage := make(map[string][]ticket.MessageToolCall, len(calls))
	for _, call := range calls {
		byMessage[call.MessageID] = append(byMessage[call.MessageID], ticket.MessageToolCall{
			ToolCallID: call.ToolCallID, Name: call.Name, Arguments: call.Arguments,
			HumanPreview: call.HumanPreview, Position: call.Position, ThoughtSignature: call.ThoughtSignature,
		})
	}
	out := make([]ticket.Message, 0, len(rows))
	for _, row := range rows {
		out = append(out, ticket.Message{
			ID: row.ID, OrganizationID: row.OrganizationID, ThreadID: row.ThreadID,
			ParentMessageID: row.ParentMessageID, AccountID: row.AccountID, AgentID: row.AgentID,
			Author: ticket.Author(row.Author), Message: row.Message, Kind: ticket.MessageKind(row.Kind),
			LLMContent: row.LLMContent, ToolCallID: row.ToolCallID, ToolName: row.ToolName,
			Significance: ticket.Significance(row.Significance), CreatedAt: row.CreatedAt,
			PublishedAt: row.PublishedAt, ToolCalls: byMessage[row.ID],
		})
	}
	return out
}

type fixtureTickets struct {
	output.TicketRepository
	rows []ticket.Message
}

func (f fixtureTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	return f.rows, len(f.rows), nil
}

// The golden harness models the read path only. Returning an error here makes
// the historical in-memory repair path run without mutating the fixture rows.
func (fixtureTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	return "", time.Time{}, errors.New("history golden fixtures are read-only")
}

type fixtureTrackers struct{ output.TicketTrackerRepository }

func (fixtureTrackers) GetByID(context.Context, string) (*tickettracker.TicketTracker, error) {
	return nil, nil
}

// noVisionAttachments is the real attachment service with no storage-backed
// vision path. It exercises the deterministic placeholder branch while keeping
// golden fixtures independent of signed URLs and image bytes.
type fixtureAttachments struct {
	messageattachments.NoopService
	byMessage map[string][]thread.MessageAttachment
}

func fixtureAttachmentService(fixture historyFixture) fixtureAttachments {
	rows := slices.Clone(fixture.Attachments)
	slices.SortFunc(rows, func(a, b attachmentRow) int {
		if c := strings.Compare(a.MessageID, b.MessageID); c != 0 {
			return c
		}
		return a.Position - b.Position
	})
	byMessage := make(map[string][]thread.MessageAttachment, len(rows))
	for _, row := range rows {
		byMessage[row.MessageID] = append(byMessage[row.MessageID], thread.MessageAttachment{
			ID: row.ID, OrganizationID: row.OrganizationID, MessageID: row.MessageID,
			ObjectID: row.ObjectID, Purpose: row.Purpose, Position: row.Position,
		})
	}
	return fixtureAttachments{byMessage: byMessage}
}

func (f fixtureAttachments) ListForMessages(context.Context, []string) (map[string][]thread.MessageAttachment, error) {
	return f.byMessage, nil
}

func (fixtureAttachments) ApplyToUserMessage(ctx context.Context, msg *output.LLMMessage, attachments []thread.MessageAttachment, model string) error {
	return messageattachments.NewService(nil, nil, neverVision{}, nil).ApplyToUserMessage(ctx, msg, attachments, model)
}

type neverVision struct{}

func (neverVision) SupportsVision(string, time.Time) bool { return false }

type canonicalMessage struct {
	Content          string              `json:"content"`
	ContentParts     []canonicalPart     `json:"content_parts"`
	ReasoningContent string              `json:"reasoning_content"`
	Role             string              `json:"role"`
	ToolCalls        []canonicalToolCall `json:"tool_calls"`
}

type canonicalPart struct {
	ImageB64  string `json:"image_b64"`
	ImageURL  string `json:"image_url"`
	MediaType string `json:"media_type"`
	Text      string `json:"text"`
	Type      string `json:"type"`
}

type canonicalToolCall struct {
	Arguments        any    `json:"arguments"`
	ID               string `json:"id"`
	Name             string `json:"name"`
	ThoughtSignature string `json:"thought_signature"`
}

func marshalHistory(messages []output.LLMMessage) ([]byte, error) {
	canonical := make([]canonicalMessage, len(messages))
	for i, message := range messages {
		canonical[i] = canonicalMessage{Content: message.Content, ReasoningContent: message.ReasoningContent, Role: string(message.Role)}
		canonical[i].ContentParts = make([]canonicalPart, len(message.ContentParts))
		for j, part := range message.ContentParts {
			canonical[i].ContentParts[j] = canonicalPart{ImageB64: part.ImageB64, ImageURL: part.ImageURL, MediaType: part.MediaType, Text: part.Text, Type: part.Type}
		}
		canonical[i].ToolCalls = make([]canonicalToolCall, len(message.ToolCalls))
		for j, call := range message.ToolCalls {
			arguments, err := canonicalArguments(call.Arguments)
			if err != nil {
				return nil, fmt.Errorf("tool call %q arguments: %w", call.ID, err)
			}
			canonical[i].ToolCalls[j] = canonicalToolCall{Arguments: arguments, ID: call.ID, Name: call.Name, ThoughtSignature: call.ThoughtSignature}
		}
	}
	data, err := json.MarshalIndent(canonical, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func canonicalArguments(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return value, nil
}

func historyGoldenRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		candidate := filepath.Join(dir, "testdata", "historygolden")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate testdata/historygolden")
		}
		dir = parent
	}
}

func nullablePosition(position *int64) int64 {
	if position == nil {
		return 0
	}
	return *position
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func lineDiff(expected, actual []byte) string {
	expectedLines := strings.Split(string(expected), "\n")
	actualLines := strings.Split(string(actual), "\n")
	max := max(len(expectedLines), len(actualLines))
	for i := 0; i < max; i++ {
		var want, got string
		if i < len(expectedLines) {
			want = expectedLines[i]
		}
		if i < len(actualLines) {
			got = actualLines[i]
		}
		if want != got {
			return fmt.Sprintf("first difference at line %d\n- %s\n+ %s", i+1, want, got)
		}
	}
	return "files differ only in an unprintable representation"
}
