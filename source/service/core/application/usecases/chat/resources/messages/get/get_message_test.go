package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	getmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	"naokiagents/service/core/domain/chat"
)

type fakeChatRepo struct {
	conv    chat.Conversation
	getErr  error
	message chat.Message
	msgErr  error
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
	return nil, nil
}
func (f *fakeChatRepo) GetMessage(context.Context, string, string) (chat.Message, error) {
	if f.msgErr != nil {
		return chat.Message{}, f.msgErr
	}
	return f.message, nil
}
func (f *fakeChatRepo) MarkLastAssistantInterrupted(context.Context, string) error { return nil }
func (f *fakeChatRepo) AcquireSendLease(context.Context, string, string, string, string, time.Duration) (chat.LeaseAcquireResult, error) {
	return "", nil
}
func (f *fakeChatRepo) ReleaseSendLease(context.Context, string, string, bool) error { return nil }

func TestGetMessage_NotOwner_ReturnsNotFound(t *testing.T) {
	repo := &fakeChatRepo{conv: chat.Conversation{ID: "conv-1", CreatedBy: "owner"}}
	uc := getmessage.NewUseCase(repo)

	_, err := uc.Execute(context.Background(), getmessage.Command{
		OrganizationID: "org-1",
		AccountID:      "other",
		ConversationID: "conv-1",
		MessageID:      "msg-1",
	})
	if !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestGetMessage_Owner_ReturnsMessage(t *testing.T) {
	repo := &fakeChatRepo{
		conv:    chat.Conversation{ID: "conv-1", CreatedBy: "acct-1"},
		message: chat.Message{ID: "msg-1", ConversationID: "conv-1", Position: 1, Role: chat.RoleUser},
	}
	uc := getmessage.NewUseCase(repo)

	resp, err := uc.Execute(context.Background(), getmessage.Command{
		OrganizationID: "org-1",
		AccountID:      "acct-1",
		ConversationID: "conv-1",
		MessageID:      "msg-1",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.ID != "msg-1" {
		t.Fatalf("id = %q", resp.ID)
	}
}
