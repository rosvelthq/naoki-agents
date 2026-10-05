package threadsv2

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/thread"
	"naokiagents/services/conversations"
)

type fakeAttachments struct {
	interfaces.MessageAttachmentsService // only ListForMessages is used
	byMessage                            map[string][]thread.MessageAttachment
	asked                                []string
	err                                  error
}

func (f *fakeAttachments) ListForMessages(_ context.Context, ids []string) (map[string][]thread.MessageAttachment, error) {
	f.asked = ids
	return f.byMessage, f.err
}

func TestListMessages_CarriesUserAttachments(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll()
	user := e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID),
		Payload: payload(t, conversations.UserView{Text: "look"}, nil)})
	agent := e.conv.add(conversations.Message{Type: conversations.TypeAssistant,
		Payload: payload(t, conversations.AssistantView{Text: "seen"}, nil)})
	atts := &fakeAttachments{byMessage: map[string][]thread.MessageAttachment{
		user.ID: {{ObjectID: "obj-1", ContentType: "image/png", Purpose: "chat", SignedURL: "https://signed/obj-1"}},
	}}
	e.attachments = atts

	rec, out := e.messages(t, "")
	if rec.Code != http.StatusOK || len(out.Messages) != 2 {
		t.Fatalf("code = %d, messages = %d", rec.Code, len(out.Messages))
	}
	if len(atts.asked) != 1 || atts.asked[0] != user.ID {
		t.Fatalf("asked for %v, want only the user row %s", atts.asked, user.ID)
	}
	got := out.Messages[0].Attachments
	if len(got) != 1 || got[0] != (AttachmentDTO{ObjectID: "obj-1", ContentType: "image/png", Purpose: "chat", SignedURL: "https://signed/obj-1"}) {
		t.Fatalf("user attachments = %+v", got)
	}
	if out.Messages[1].ID != agent.ID || out.Messages[1].Attachments != nil {
		t.Fatalf("agent row = %+v, want no attachments", out.Messages[1])
	}
}

func TestListMessages_AttachmentFailureKeepsTheTranscript(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll()
	e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID),
		Payload: payload(t, conversations.UserView{Text: "look"}, nil)})
	e.attachments = &fakeAttachments{err: errors.New("storage down")}

	rec, out := e.messages(t, "")
	if rec.Code != http.StatusOK || len(out.Messages) != 1 || out.Messages[0].Attachments != nil {
		t.Fatalf("code = %d, messages = %+v; want the row without previews", rec.Code, out.Messages)
	}
}
