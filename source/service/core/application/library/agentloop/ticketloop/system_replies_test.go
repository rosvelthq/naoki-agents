package ticketloop_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/agentloop/ticketloop"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type replyTickets struct {
	threads  []ticket.Thread
	messages []ticket.Message
	updates  map[string]string
	nextID   int
}

func (f *replyTickets) next(prefix string) string {
	f.nextID++
	return fmt.Sprintf("%s-%d", prefix, f.nextID)
}

func (f *replyTickets) CreateThread(_ context.Context, t ticket.Thread) (string, error) {
	id := f.next("th")
	t.ID = id
	f.threads = append(f.threads, t)
	return id, nil
}

func (f *replyTickets) ListThreads(_ context.Context, ticketID string, _, _ int) ([]ticket.Thread, int, error) {
	var out []ticket.Thread
	for _, th := range f.threads {
		if th.TicketID == ticketID {
			out = append(out, th)
		}
	}
	return out, len(out), nil
}

func (f *replyTickets) CreateMessage(_ context.Context, m ticket.Message) (string, time.Time, error) {
	id := f.next("msg")
	m.ID = id
	m.CreatedAt = time.Now().UTC()
	f.messages = append(f.messages, m)
	return id, m.CreatedAt, nil
}

func (f *replyTickets) ListMessages(_ context.Context, threadID string, _, _ int) ([]ticket.Message, int, error) {
	var out []ticket.Message
	for _, m := range f.messages {
		if m.ThreadID == threadID {
			out = append(out, m)
		}
	}
	return out, len(out), nil
}

func (f *replyTickets) UpdateMessageContent(_ context.Context, messageID, content string) error {
	if f.updates == nil {
		f.updates = map[string]string{}
	}
	f.updates[messageID] = content
	for i := range f.messages {
		if f.messages[i].ID == messageID {
			f.messages[i].Message = content
			return nil
		}
	}
	return nil
}

func (f *replyTickets) GetByID(context.Context, string) (*ticket.Ticket, error) { return nil, nil }
func (f *replyTickets) Create(context.Context, ticket.Ticket) (string, error)   { return "", nil }
func (f *replyTickets) Update(context.Context, ticket.Ticket) error             { return nil }
func (f *replyTickets) Delete(context.Context, string) error                    { return nil }
func (f *replyTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}
func (f *replyTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	return nil, nil
}
func (f *replyTickets) ListByProjectAndKind(context.Context, string, ticket.Kind, int, int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}
func (f *replyTickets) AddLabel(context.Context, string, string) error    { return nil }
func (f *replyTickets) RemoveLabel(context.Context, string, string) error { return nil }
func (f *replyTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	return nil, 0, nil
}
func (f *replyTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	return "", nil
}
func (f *replyTickets) LinkChildren(context.Context, string, []string) error { return nil }
func (f *replyTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	return nil, nil
}
func (f *replyTickets) RemoveRelation(context.Context, string) error { return nil }
func (f *replyTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	return nil, 0, nil
}
func (f *replyTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (f *replyTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (f *replyTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (f *replyTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	return nil, nil
}
func (f *replyTickets) DeleteThread(context.Context, string) error            { return nil }
func (f *replyTickets) UpdateThread(context.Context, ticket.Thread) error     { return nil }
func (f *replyTickets) AddThreadMember(context.Context, string, string) error { return nil }
func (f *replyTickets) RemoveThreadMember(context.Context, string, string) error {
	return nil
}
func (f *replyTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	return nil, nil
}
func (f *replyTickets) UpdateUserMessageContent(context.Context, string, string) error {
	return nil
}
func (f *replyTickets) DeleteUserMessage(context.Context, string) error { return nil }
func (f *replyTickets) PublishMessages(context.Context, []string, time.Time) error {
	return nil
}
func (f *replyTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (f *replyTickets) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
}

var _ output.TicketRepository = (*replyTickets)(nil)

type noopBroadcast struct{}

func (noopBroadcast) Publish(context.Context, ...interfaces.BroadcastEnvelope) error { return nil }

func TestEnsureJobParent_Append_Seal(t *testing.T) {
	repo := &replyTickets{}
	marker := ticketloop.RunMarker("log-1", "job-1")
	threadID, parentID, err := ticketloop.EnsureJobParent(context.Background(), repo, noopBroadcast{}, "tk-1", marker, "Evaluation at base")
	if err != nil {
		t.Fatalf("EnsureJobParent: %v", err)
	}
	if threadID == "" || parentID == "" {
		t.Fatal("expected thread and parent ids")
	}
	if len(repo.messages) != 1 || repo.messages[0].ParentMessageID != nil {
		t.Fatalf("want one top-level parent, got %+v", repo.messages)
	}
	if !strings.HasPrefix(repo.messages[0].Message, "<!-- nkjob:log-1@job-1 -->") {
		t.Fatalf("parent marker = %q", repo.messages[0].Message)
	}

	events := ticketloop.SystemReplyEvents(repo, noopBroadcast{}, "tk-1", threadID, parentID, nil)
	if err := events.OnConversationAppend(context.Background(), output.LLMMessage{
		Role: output.LLMRoleAssistant, Content: "looking",
		ToolCalls: []output.LLMToolCall{{ID: "c1", Name: "naoki_list_dir"}},
	}); err != nil {
		t.Fatalf("append: %v", err)
	}
	if err := events.OnConversationAppend(context.Background(), output.LLMMessage{
		Role: output.LLMMessageRole("tool:c1"), Content: `{}`,
	}); err != nil {
		t.Fatalf("append tool: %v", err)
	}
	if len(repo.messages) != 3 {
		t.Fatalf("messages=%d want 3", len(repo.messages))
	}
	for _, m := range repo.messages[1:] {
		if m.ParentMessageID == nil || *m.ParentMessageID != parentID {
			t.Fatalf("reply parent=%v want %s", m.ParentMessageID, parentID)
		}
	}

	final := marker + "\n### done\n"
	if err := ticketloop.SealJobParent(context.Background(), repo, noopBroadcast{}, "tk-1", threadID, parentID, marker, final); err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !strings.Contains(repo.updates[parentID], "done") {
		t.Fatalf("sealed=%q", repo.updates[parentID])
	}
}

func TestEnsureJobParent_AlwaysCreatesNewParent(t *testing.T) {
	repo := &replyTickets{}
	marker := ticketloop.RunMarker("log-1", "job-1")
	_, parent1, err := ticketloop.EnsureJobParent(context.Background(), repo, noopBroadcast{}, "tk-1", marker, "at base")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	marker2 := ticketloop.RunMarker("log-2", "job-1")
	_, parent2, err := ticketloop.EnsureJobParent(context.Background(), repo, noopBroadcast{}, "tk-1", marker2, "at base")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if parent1 == parent2 {
		t.Fatalf("expected distinct parents, both %s", parent1)
	}
	if len(repo.messages) != 2 {
		t.Fatalf("messages=%d want 2 top-level parents", len(repo.messages))
	}
}

func TestRunMarker(t *testing.T) {
	if got := ticketloop.RunMarker("log-a", "job-b"); got != "<!-- nkjob:log-a@job-b -->" {
		t.Fatalf("got %q", got)
	}
}
