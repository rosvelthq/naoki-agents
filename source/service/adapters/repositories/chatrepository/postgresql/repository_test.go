package postgresql

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

const testOrgID = "test-org-id"

func TestCreateConversationWithOwnerDelegatesToConversations(t *testing.T) {
	now := time.Date(2026, time.June, 23, 12, 0, 0, 0, time.UTC)
	title := "Assistant"
	fake := &fakeConversations{createThread: func(_ context.Context, cmd conversations.CreateThread) (conversations.Thread, error) {
		if cmd.OrganizationID != testOrgID || cmd.Type != conversations.ThreadAssistant || len(cmd.Members) != 1 || cmd.Members[0] != "acct-1" {
			t.Fatalf("CreateThread command = %#v", cmd)
		}
		return conversations.Thread{OrganizationID: testOrgID, ID: "conv-1", Type: cmd.Type, Title: cmd.Title, CreatedBy: cmd.CreatedBy, CreatedAt: now, UpdatedAt: now}, nil
	}}
	repo := NewRepository(currentorganization.New(testOrgID), fake)
	got, err := repo.CreateConversationWithOwner(context.Background(), chat.Conversation{Title: &title}, "acct-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "conv-1" || got.CreatedBy != "acct-1" || got.Title == nil || *got.Title != title {
		t.Fatalf("conversation = %#v", got)
	}
}

func TestGetConversationMapsCrossOrganizationNotFound(t *testing.T) {
	fake := &fakeConversations{getThread: func(_ context.Context, cmd conversations.GetThread) (conversations.Thread, error) {
		if cmd.OrganizationID != testOrgID {
			t.Fatalf("organization = %q", cmd.OrganizationID)
		}
		return conversations.Thread{}, conversations.ErrNotFound
	}}
	repo := NewRepository(currentorganization.New(testOrgID), fake)
	_, err := repo.GetConversation(context.Background(), "conv-shared")
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("error = %v, want chat.ErrNotFound", err)
	}
}

func TestAppendMessagePreservesLegacyIDPositionAndContent(t *testing.T) {
	now := time.Date(2026, time.June, 23, 12, 0, 0, 0, time.UTC)
	accountID := "acct-1"
	position := int64(7)
	fake := &fakeConversations{
		tail: func(_ context.Context, _ conversations.Tail) ([]conversations.Message, error) {
			return nil, nil
		},
		append: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			if len(cmd.Messages) != 1 || cmd.Messages[0].Type != conversations.TypeUser || cmd.Messages[0].AccountID == nil {
				t.Fatalf("Append command = %#v", cmd)
			}
			row := cmd.Messages[0]
			return []conversations.Message{{OrganizationID: testOrgID, ID: "msg-1", ThreadID: cmd.ThreadID, Position: &position, Type: row.Type, AccountID: row.AccountID, Payload: row.Payload, CreatedAt: now}}, nil
		},
	}
	repo := NewRepository(currentorganization.New(testOrgID), fake)
	content := json.RawMessage(`{"text":"hi"}`)
	got, err := repo.AppendMessage(context.Background(), chat.Message{ConversationID: "conv-1", Role: chat.RoleUser, AccountID: &accountID, Content: content})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "msg-1" || got.Position != position || !got.CreatedAt.Equal(now) || string(got.Content) != string(content) {
		t.Fatalf("message = %#v", got)
	}
}

func TestAcquireSendLeaseMapsResults(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want chat.LeaseAcquireResult
	}{
		{name: "acquired", want: chat.LeaseAcquired},
		{name: "busy", err: conversations.ErrLeaseBusy, want: chat.LeaseBusy},
		{name: "not found", err: conversations.ErrNotFound, want: chat.LeaseNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeConversations{acquireLease: func(_ context.Context, cmd conversations.AcquireLease) (conversations.Lease, error) {
				if cmd.Kind != conversations.LeaseSend || cmd.AccountID != "acct-1" || cmd.LeaseID != "lease-1" {
					t.Fatalf("AcquireLease command = %#v", cmd)
				}
				return conversations.Lease{}, tt.err
			}}
			repo := NewRepository(currentorganization.New(testOrgID), fake)
			got, err := repo.AcquireSendLease(context.Background(), "conv-1", "acct-1", "lease-1", 10*time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("result = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReleaseSendLeaseAppendsInterruptedTurnEvent(t *testing.T) {
	position := int64(1)
	released := false
	fake := &fakeConversations{
		releaseLease: func(_ context.Context, cmd conversations.ReleaseLease) error {
			released = true
			if cmd.Kind != conversations.LeaseSend || cmd.LeaseID != "lease-1" {
				t.Fatalf("ReleaseLease command = %#v", cmd)
			}
			return nil
		},
		tail: func(context.Context, conversations.Tail) ([]conversations.Message, error) {
			return []conversations.Message{{ID: "user-1", Type: conversations.TypeUser, Position: &position}}, nil
		},
		append: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			if !released {
				t.Fatal("interruption appended before the lease was released")
			}
			if len(cmd.Messages) != 1 || cmd.Messages[0].Type != conversations.TypeEvent || cmd.Messages[0].TurnID == nil || *cmd.Messages[0].TurnID != "user-1" {
				t.Fatalf("Append command = %#v", cmd)
			}
			var view conversations.EventView
			if err := cmd.Messages[0].Payload.DecodeView(&view); err != nil {
				t.Fatal(err)
			}
			if view.Kind != conversations.EventTurnEnded || view.Status != conversations.TurnInterrupted || view.StopReason != "legacy_release" {
				t.Fatalf("event = %#v", view)
			}
			return []conversations.Message{{}}, nil
		},
	}
	repo := NewRepository(currentorganization.New(testOrgID), fake)
	if err := repo.ReleaseSendLease(context.Background(), "conv-1", "lease-1", true); err != nil {
		t.Fatal(err)
	}
}

type fakeConversations struct {
	createThread func(context.Context, conversations.CreateThread) (conversations.Thread, error)
	getThread    func(context.Context, conversations.GetThread) (conversations.Thread, error)
	append       func(context.Context, conversations.Append) ([]conversations.Message, error)
	tail         func(context.Context, conversations.Tail) ([]conversations.Message, error)
	acquireLease func(context.Context, conversations.AcquireLease) (conversations.Lease, error)
	releaseLease func(context.Context, conversations.ReleaseLease) error
}

func (f *fakeConversations) CreateThread(ctx context.Context, cmd conversations.CreateThread) (conversations.Thread, error) {
	if f.createThread != nil {
		return f.createThread(ctx, cmd)
	}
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
func (*fakeConversations) List(context.Context, conversations.List) (conversations.Page, error) {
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
func (*fakeConversations) Queued(context.Context, conversations.Queued) ([]conversations.Message, error) {
	return nil, nil
}
func (*fakeConversations) GetMessage(context.Context, conversations.GetMessage) (conversations.Message, error) {
	return conversations.Message{}, nil
}
func (*fakeConversations) ReplacePayload(context.Context, conversations.ReplacePayload) (conversations.Message, error) {
	return conversations.Message{}, nil
}
func (*fakeConversations) EditUserMessage(context.Context, conversations.EditUserMessage) (conversations.Message, error) {
	return conversations.Message{}, nil
}
func (*fakeConversations) DeleteUserMessage(context.Context, conversations.DeleteUserMessage) error {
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
func (*fakeConversations) TouchLease(context.Context, conversations.TouchLease) error {
	return nil
}

func (f *fakeConversations) ReleaseLease(ctx context.Context, cmd conversations.ReleaseLease) error {
	if f.releaseLease != nil {
		return f.releaseLease(ctx, cmd)
	}
	return nil
}

func (*fakeConversations) ListVersionMarks(context.Context, conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	return nil, nil
}

func (*fakeConversations) SetVersionMark(context.Context, conversations.SetVersionMark) (*conversations.VersionMark, error) {
	return nil, nil
}
