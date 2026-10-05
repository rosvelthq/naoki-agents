package library

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func TestFilterOutConversationRows(t *testing.T) {
	rows := []conversations.Message{{ID: "visible-1"}, {ID: "pending"}, {ID: "visible-2"}, {ID: "cancelled"}}
	got := FilterOutConversationRows(rows, []string{"pending", "cancelled"})
	if len(got) != 2 || got[0].ID != "visible-1" || got[1].ID != "visible-2" {
		t.Fatalf("got=%+v", got)
	}
}

func TestInboundToLLMMessages(t *testing.T) {
	rows := []ticket.SessionInbound{
		{Content: "  hello  "},
		{Content: "   "},
	}
	got := inboundToLLMMessages(rows)
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0].Role != output.LLMRoleUser || got[0].Content != "hello" {
		t.Fatalf("got[0]=%+v", got[0])
	}
	if got[1].Content != "(attachment)" {
		t.Fatalf("got[1]=%+v", got[1])
	}
}

func TestHiddenInboundMessageIDs(t *testing.T) {
	state := &testutil.MockSessionStateRepository{
		ListCancelledInboundMessageIDsFn: func(context.Context, string) ([]string, error) {
			return []string{"c1"}, nil
		},
		ListPendingInboundMessageIDsFn: func(context.Context, string) ([]string, error) {
			return []string{"p1"}, nil
		},
	}
	got, err := HiddenInboundMessageIDs(context.Background(), state, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got=%v", got)
	}
}

func TestPromoteClaimedInboundPublishesAt(t *testing.T) {
	msgID := "msg-1"
	var published []string
	tickets := &testutil.MockTicketRepository{
		PublishMessagesFn: func(_ context.Context, messageIDs []string, at time.Time) error {
			if at.IsZero() {
				t.Fatal("expected non-zero at")
			}
			published = append([]string{}, messageIDs...)
			return nil
		},
		GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
			return &ticket.Message{ID: id, ThreadID: "th", Author: ticket.AuthorUser, Message: "queued"}, nil
		},
	}
	rows := []ticket.SessionInbound{{
		Content:   "queued",
		MessageID: &msgID,
	}}
	msgs, err := promoteClaimedInbound(context.Background(), tickets, nil, nil, "ticket-1", rows, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 || published[0] != msgID {
		t.Fatalf("published=%v", published)
	}
	if len(msgs) != 1 || msgs[0].Content != "queued" {
		t.Fatalf("msgs=%+v", msgs)
	}
}

func TestClaimedInboundWithAttachmentsUsesFlatConversationHistory(t *testing.T) {
	msgID := "msg-flat"
	position := int64(7)
	flat := conversations.Message{ID: msgID, Type: conversations.TypeUser, Position: &position}
	var built []conversations.Message
	history := &testutil.MockConversationHistory{
		GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
			if q.OrganizationID != "org-1" || q.MessageID != msgID {
				t.Fatalf("GetMessage query = %+v", q)
			}
			return flat, nil
		},
		BuildFn: func(_ context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
			built = append([]conversations.Message(nil), rows...)
			if opts.Attachments == nil || opts.Model != "model-1" {
				t.Fatalf("history options = %+v", opts)
			}
			return []output.LLMMessage{{Role: output.LLMRoleUser, Content: "hydrated"}}, nil
		},
	}
	rows := []ticket.SessionInbound{{
		OrganizationID: "org-1", Content: "queued", MessageID: &msgID, AttachmentIDs: []string{"object-1"},
	}}
	got, err := claimedInboundToLLM(context.Background(), history, attachmentStub{}, "model-1", rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(built) != 1 || built[0].ID != msgID {
		t.Fatalf("built rows = %+v", built)
	}
	if len(got) != 1 || got[0].Content != "hydrated" {
		t.Fatalf("history = %+v", got)
	}
}

// A queued message gone since it was claimed is skipped, as before the flat
// model; the turn does not fail for it. The rest still reaches the model.
func TestClaimedInboundSkipsAMessageThatNoLongerExists(t *testing.T) {
	gone, kept := "msg-gone", "msg-kept"
	history := &testutil.MockConversationHistory{
		GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
			if q.MessageID == gone {
				return conversations.Message{}, conversations.ErrNotFound
			}
			return conversations.Message{ID: q.MessageID, Type: conversations.TypeUser}, nil
		},
		BuildFn: func(_ context.Context, rows []conversations.Message, _ interfaces.HistoryOptions) ([]output.LLMMessage, error) {
			if len(rows) != 1 || rows[0].ID != kept {
				t.Fatalf("built rows = %+v, want only %s", rows, kept)
			}
			return []output.LLMMessage{{Role: output.LLMRoleUser, Content: "kept"}}, nil
		},
	}
	rows := []ticket.SessionInbound{
		{OrganizationID: "org-1", MessageID: &gone, AttachmentIDs: []string{"o-1"}},
		{OrganizationID: "org-1", MessageID: &kept, AttachmentIDs: []string{"o-2"}},
	}
	got, err := claimedInboundToLLM(context.Background(), history, attachmentStub{}, "m", rows)
	if err != nil || len(got) != 1 || got[0].Content != "kept" {
		t.Fatalf("got %+v, %v; want the kept message and no error", got, err)
	}
}

type attachmentStub struct{}

func (attachmentStub) ValidatePending(context.Context, string, string, string, []string) ([]interfaces.ValidatedAttachment, error) {
	return nil, nil
}
func (attachmentStub) LinkAfterMessage(context.Context, string, string, []interfaces.ValidatedAttachment) error {
	return nil
}
func (attachmentStub) ReplaceLinked(context.Context, string, string, string, string, []string) error {
	return nil
}
func (attachmentStub) CreateLinked(_ context.Context, _ string, _ []interfaces.ValidatedAttachment, create func(context.Context) (string, error)) (string, error) {
	return create(context.Background())
}
func (attachmentStub) ListForMessages(context.Context, []string) (map[string][]thread.MessageAttachment, error) {
	return nil, nil
}
func (attachmentStub) ApplyToUserMessage(context.Context, *output.LLMMessage, []thread.MessageAttachment, string) error {
	return nil
}
