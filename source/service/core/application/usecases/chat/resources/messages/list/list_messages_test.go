package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	listmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
	"naokiagents/service/core/domain/chat"
)

type fakeChatRepo struct {
	conv     chat.Conversation
	getErr   error
	messages []chat.Message
	listErr  error
}

func (f *fakeChatRepo) CreateConversationWithOwner(context.Context, chat.Conversation, string) (chat.Conversation, error) {
	return chat.Conversation{}, nil
}
func (f *fakeChatRepo) GetConversation(context.Context, string, string) (chat.Conversation, error) {
	if f.getErr != nil {
		return chat.Conversation{}, f.getErr
	}
	return f.conv, nil
}
func (f *fakeChatRepo) ListConversations(context.Context, string, string, bool) ([]chat.Conversation, error) {
	return nil, nil
}
func (f *fakeChatRepo) UpdateConversation(context.Context, chat.Conversation) error { return nil }
func (f *fakeChatRepo) AppendMessage(context.Context, chat.Message) (chat.Message, error) {
	return chat.Message{}, nil
}
func (f *fakeChatRepo) ListMessages(context.Context, string, int64, int) ([]chat.Message, error) {
	return f.messages, f.listErr
}
func (f *fakeChatRepo) GetMessage(context.Context, string, string) (chat.Message, error) {
	return chat.Message{}, nil
}
func (f *fakeChatRepo) MarkLastAssistantInterrupted(context.Context, string) error { return nil }
func (f *fakeChatRepo) AcquireSendLease(context.Context, string, string, string, string, time.Duration) (chat.LeaseAcquireResult, error) {
	return "", nil
}
func (f *fakeChatRepo) ReleaseSendLease(context.Context, string, string, bool) error { return nil }

func TestListMessages_NotOwner_ReturnsNotFound(t *testing.T) {
	repo := &fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "owner"}}
	uc := listmessages.NewUseCase(repo)

	_, err := uc.Execute(context.Background(), listmessages.Command{
		OrganizationID: "org-1",
		AccountID:      "other",
		ConversationID: "conv-1",
	})
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestListMessages_Owner_ReturnsMessages(t *testing.T) {
	repo := &fakeChatRepo{
		conv:     chat.Conversation{ID: "conv-1", CreatedBy: "acct-1"},
		messages: []chat.Message{{ID: "msg-1", ConversationID: "conv-1", Position: 1, Role: chat.RoleUser}},
	}
	uc := listmessages.NewUseCase(repo)

	resp, err := uc.Execute(context.Background(), listmessages.Command{
		OrganizationID: "org-1",
		AccountID:      "acct-1",
		ConversationID: "conv-1",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "msg-1" {
		t.Fatalf("items = %+v", resp.Items)
	}
}
