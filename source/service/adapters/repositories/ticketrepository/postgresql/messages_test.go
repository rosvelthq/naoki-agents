package postgresql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func TestCreateMessageDelegatesOneAssistantRowAndPreservesID(t *testing.T) {
	now := time.Date(2026, time.July, 15, 12, 0, 0, 0, time.UTC)
	parentID := "parent-1"
	agentID := "agent-1"
	fake := &fakeConversations{
		tail: func(_ context.Context, q conversations.Tail) ([]conversations.Message, error) {
			if q.MaxRows != 1000 {
				t.Fatalf("MaxRows = %d", q.MaxRows)
			}
			return nil, nil
		},
		append: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			if cmd.OrganizationID != testOrgID || cmd.ThreadID != "th-1" || cmd.Queue || len(cmd.Messages) != 1 {
				t.Fatalf("Append command = %#v", cmd)
			}
			message := cmd.Messages[0]
			if message.ID != "msg-1" || message.Type != conversations.TypeAssistant || message.ParentMessageID == nil || *message.ParentMessageID != parentID || message.TurnID == nil || *message.TurnID != parentID || message.AgentID == nil || *message.AgentID != agentID {
				t.Fatalf("new message = %#v", message)
			}
			var view conversations.AssistantView
			var llm conversations.AssistantLLM
			if err := message.Payload.DecodeView(&view); err != nil {
				t.Fatal(err)
			}
			if err := message.Payload.DecodeLLM(&llm); err != nil {
				t.Fatal(err)
			}
			if len(view.Calls) != 2 || view.Calls[0].Name != "first" || view.Calls[1].Name != "second" || len(llm.Calls) != 2 {
				t.Fatalf("assistant payload = view %#v llm %#v", view, llm)
			}
			return []conversations.Message{{ID: message.ID, CreatedAt: now}}, nil
		},
	}
	r := repo.NewRepository(nil, currentorganization.New(testOrgID), fake)
	id, createdAt, err := r.CreateMessage(context.Background(), ticket.Message{
		ID: "msg-1", ThreadID: "th-1", ParentMessageID: &parentID, AgentID: &agentID,
		Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, Message: "hello",
		ToolCalls: []ticket.MessageToolCall{
			{ToolCallID: "call-1", Name: "first", Arguments: `{"n":1}`, HumanPreview: "one", Position: 0},
			{ToolCallID: "call-2", Name: "second", Arguments: `{"n":2}`, HumanPreview: "two", Position: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "msg-1" || !createdAt.Equal(now) {
		t.Fatalf("id = %q, createdAt = %v", id, createdAt)
	}
}

func TestCreateMessageUsesLatestPublishedUserAsTurn(t *testing.T) {
	position := int64(3)
	fake := &fakeConversations{
		tail: func(context.Context, conversations.Tail) ([]conversations.Message, error) {
			return []conversations.Message{
				{ID: "old-user", Type: conversations.TypeUser, Position: &position},
				{ID: "assistant", Type: conversations.TypeAssistant, Position: &position},
			}, nil
		},
		append: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			if cmd.Messages[0].TurnID == nil || *cmd.Messages[0].TurnID != "old-user" {
				t.Fatalf("TurnID = %v", cmd.Messages[0].TurnID)
			}
			return []conversations.Message{{ID: "generated"}}, nil
		},
	}
	r := repo.NewRepository(nil, currentorganization.New(testOrgID), fake)
	if _, _, err := r.CreateMessage(context.Background(), ticket.Message{ThreadID: "th-1", Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant}); err != nil {
		t.Fatal(err)
	}
}

func TestListMessagesSlicesLegacyProjectionAndPlacesQueuedLast(t *testing.T) {
	position1, position2, position3 := int64(1), int64(2), int64(3)
	userPayload, _ := conversations.NewPayload(conversations.UserView{Text: "first"}, nil)
	modePayload, _ := conversations.NewPayload(conversations.EventView{Kind: conversations.EventModeChanged, Mode: "plan"}, nil)
	assistantPayload, _ := conversations.NewPayload(conversations.AssistantView{Text: "second"}, nil)
	queuedPayload, _ := conversations.NewPayload(conversations.UserView{Text: "queued"}, nil)
	accountID := "account-1"
	fake := &fakeConversations{
		getThread: func(context.Context, conversations.GetThread) (conversations.Thread, error) {
			return conversations.Thread{Type: conversations.ThreadAssistant}, nil
		},
		list: func(context.Context, conversations.List) (conversations.Page, error) {
			return conversations.Page{Messages: []conversations.Message{
				{ID: "user", Type: conversations.TypeUser, Position: &position1, AccountID: &accountID, Payload: userPayload},
				{ID: "mode", Type: conversations.TypeEvent, Position: &position2, Payload: modePayload},
				{ID: "assistant", Type: conversations.TypeAssistant, Position: &position3, Payload: assistantPayload},
			}}, nil
		},
		queued: func(context.Context, conversations.Queued) ([]conversations.Message, error) {
			return []conversations.Message{{ID: "queued", Type: conversations.TypeUser, AccountID: &accountID, Payload: queuedPayload}}, nil
		},
	}
	r := repo.NewRepository(nil, currentorganization.New(testOrgID), fake)
	got, total, err := r.ListMessages(context.Background(), "th-1", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(got) != 1 || got[0].ID != "assistant" {
		t.Fatalf("total = %d, messages = %#v", total, got)
	}
	all, _, err := r.ListMessages(context.Background(), "th-1", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[2].ID != "queued" || all[2].PublishedAt != nil {
		t.Fatalf("messages = %#v", all)
	}
}

func TestEditAndDeleteUseAccountFromStoredMessage(t *testing.T) {
	accountID := "account-1"
	row := conversations.Message{ID: "message-1", Type: conversations.TypeUser, AccountID: &accountID}
	editCalls, deleteCalls := 0, 0
	fake := &fakeConversations{
		getMessage: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
			if q.ThreadID != "" || q.OrganizationID != testOrgID {
				t.Fatalf("GetMessage query = %#v", q)
			}
			return row, nil
		},
		editUserMessage: func(_ context.Context, cmd conversations.EditUserMessage) (conversations.Message, error) {
			editCalls++
			if cmd.AccountID != accountID || cmd.Text != "updated" {
				t.Fatalf("EditUserMessage command = %#v", cmd)
			}
			return row, nil
		},
		deleteUserMessage: func(_ context.Context, cmd conversations.DeleteUserMessage) error {
			deleteCalls++
			if cmd.AccountID != accountID {
				t.Fatalf("DeleteUserMessage command = %#v", cmd)
			}
			return nil
		},
	}
	r := repo.NewRepository(nil, currentorganization.New(testOrgID), fake)
	if err := r.UpdateUserMessageContent(context.Background(), "message-1", "updated"); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteUserMessage(context.Background(), "message-1"); err != nil {
		t.Fatal(err)
	}
	if editCalls != 1 || deleteCalls != 1 {
		t.Fatalf("edit calls = %d, delete calls = %d", editCalls, deleteCalls)
	}
}

// The heartbeat must work from any replica: a repository that never acquired
// the lease (another process did) still touches it by id alone.
func TestTouchAgenticLeaseNeedsOnlyTheLeaseID(t *testing.T) {
	var calls []conversations.TouchLease
	fake := &fakeConversations{touchLease: func(_ context.Context, cmd conversations.TouchLease) error {
		calls = append(calls, cmd)
		return nil
	}}
	r := repo.NewRepository(nil, currentorganization.New(testOrgID), fake)
	if err := r.TouchAgenticSendLease(context.Background(), "thread-1", "lease-1"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].LeaseID != "lease-1" || calls[0].ThreadID != "thread-1" || calls[0].Kind != conversations.LeaseAgentic || calls[0].OrganizationID != testOrgID {
		t.Fatalf("TouchLease calls = %#v", calls)
	}
	lost := &fakeConversations{touchLease: func(context.Context, conversations.TouchLease) error { return conversations.ErrLeaseLost }}
	if err := repo.NewRepository(nil, currentorganization.New(testOrgID), lost).TouchAgenticSendLease(context.Background(), "thread-1", "lease-1"); !errors.Is(err, conversations.ErrLeaseLost) {
		t.Fatalf("a lost lease must surface ErrLeaseLost, got %v", err)
	}
}

type fakeConversations struct {
	getThread         func(context.Context, conversations.GetThread) (conversations.Thread, error)
	append            func(context.Context, conversations.Append) ([]conversations.Message, error)
	list              func(context.Context, conversations.List) (conversations.Page, error)
	tail              func(context.Context, conversations.Tail) ([]conversations.Message, error)
	queued            func(context.Context, conversations.Queued) ([]conversations.Message, error)
	getMessage        func(context.Context, conversations.GetMessage) (conversations.Message, error)
	editUserMessage   func(context.Context, conversations.EditUserMessage) (conversations.Message, error)
	deleteUserMessage func(context.Context, conversations.DeleteUserMessage) error
	acquireLease      func(context.Context, conversations.AcquireLease) (conversations.Lease, error)
	touchLease        func(context.Context, conversations.TouchLease) error
}

func (*fakeConversations) CreateThread(context.Context, conversations.CreateThread) (conversations.Thread, error) {
	return conversations.Thread{}, nil
}
func (f *fakeConversations) GetThread(ctx context.Context, q conversations.GetThread) (conversations.Thread, error) {
	if f.getThread != nil {
		return f.getThread(ctx, q)
	}
	return conversations.Thread{}, nil
}
func (*fakeConversations) ListThreads(context.Context, conversations.ListThreads) ([]conversations.Thread, error) {
	return nil, nil
}
func (*fakeConversations) UpdateThread(context.Context, conversations.UpdateThread) (conversations.Thread, error) {
	return conversations.Thread{}, nil
}
func (*fakeConversations) ForkThread(context.Context, conversations.ForkThread) (conversations.Thread, error) {
	return conversations.Thread{}, nil
}
func (f *fakeConversations) Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	if f.append != nil {
		return f.append(ctx, cmd)
	}
	return nil, nil
}
func (*fakeConversations) AppendSpawned(context.Context, conversations.AppendSpawned) (conversations.Message, error) {
	return conversations.Message{}, nil
}
func (*fakeConversations) Publish(context.Context, conversations.Publish) ([]conversations.Message, error) {
	return nil, nil
}
func (f *fakeConversations) List(ctx context.Context, q conversations.List) (conversations.Page, error) {
	if f.list != nil {
		return f.list(ctx, q)
	}
	return conversations.Page{}, nil
}
func (f *fakeConversations) Tail(ctx context.Context, q conversations.Tail) ([]conversations.Message, error) {
	if f.tail != nil {
		return f.tail(ctx, q)
	}
	return nil, nil
}
func (f *fakeConversations) LatestEvents(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error) {
	return nil, nil
}

func (f *fakeConversations) ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error) {
	// Same rule as the service: the open turn is the newest published user
	// row. Derived from the tail each test already configures.
	if f.tail == nil {
		return conversations.ThreadState{}, nil
	}
	rows, err := f.tail(ctx, conversations.Tail{OrganizationID: q.OrganizationID, ThreadID: q.ThreadID, MaxRows: 1000})
	if err != nil {
		return conversations.ThreadState{}, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Position != nil && rows[i].Type == conversations.TypeUser {
			return conversations.ThreadState{OpenTurnID: rows[i].ID}, nil
		}
	}
	return conversations.ThreadState{}, nil
}
func (f *fakeConversations) Queued(ctx context.Context, q conversations.Queued) ([]conversations.Message, error) {
	if f.queued != nil {
		return f.queued(ctx, q)
	}
	return nil, nil
}
func (f *fakeConversations) GetMessage(ctx context.Context, q conversations.GetMessage) (conversations.Message, error) {
	if f.getMessage != nil {
		return f.getMessage(ctx, q)
	}
	return conversations.Message{}, nil
}
func (*fakeConversations) ReplacePayload(context.Context, conversations.ReplacePayload) (conversations.Message, error) {
	return conversations.Message{}, nil
}
func (f *fakeConversations) EditUserMessage(ctx context.Context, cmd conversations.EditUserMessage) (conversations.Message, error) {
	if f.editUserMessage != nil {
		return f.editUserMessage(ctx, cmd)
	}
	return conversations.Message{}, nil
}
func (f *fakeConversations) DeleteUserMessage(ctx context.Context, cmd conversations.DeleteUserMessage) error {
	if f.deleteUserMessage != nil {
		return f.deleteUserMessage(ctx, cmd)
	}
	return nil
}
func (*fakeConversations) Redact(context.Context, conversations.Redact) (int, error) {
	return 0, nil
}

func (f *fakeConversations) AcquireLease(ctx context.Context, cmd conversations.AcquireLease) (conversations.Lease, error) {
	if f.acquireLease != nil {
		return f.acquireLease(ctx, cmd)
	}
	return conversations.Lease{}, nil
}
func (f *fakeConversations) TouchLease(ctx context.Context, cmd conversations.TouchLease) error {
	if f.touchLease != nil {
		return f.touchLease(ctx, cmd)
	}
	return nil
}

func (*fakeConversations) ReleaseLease(context.Context, conversations.ReleaseLease) error {
	return nil
}

func (*fakeConversations) ListVersionMarks(context.Context, conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	return nil, nil
}

func (*fakeConversations) SetVersionMark(context.Context, conversations.SetVersionMark) (*conversations.VersionMark, error) {
	return nil, nil
}
