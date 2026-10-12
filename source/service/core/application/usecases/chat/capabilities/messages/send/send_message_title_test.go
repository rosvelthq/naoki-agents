package send

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

func TestConversationTitle(t *testing.T) {
	long := strings.Repeat("palabra ", 20)
	cases := []struct{ name, in, want string }{
		{"first line", "Arma un landing\ncon precios", "Arma un landing"},
		{"hidden directives dropped", "<naoki-directives>\n- plan mode\n</naoki-directives>\n\nQuiero una app", "Quiero una app"},
		{"spaces collapsed", "  hola    mundo  ", "hola mundo"},
		{"attachments only", "   ", ""},
	}
	for _, tc := range cases {
		if got := conversationTitle(tc.in); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	got := conversationTitle(long)
	if n := len([]rune(got)); n > maxTitleRunes || !strings.HasSuffix(got, "…") {
		t.Errorf("long title = %q (%d runes), want clipped to %d with an ellipsis", got, n, maxTitleRunes)
	}
}

type titleChats struct {
	output.ChatRepository
	written []chat.Conversation
}

func (c *titleChats) UpdateConversation(_ context.Context, conv chat.Conversation) error {
	c.written = append(c.written, conv)
	return nil
}

func TestNameUntitledOnlyNamesUntitled(t *testing.T) {
	chats := &titleChats{}
	u := &UseCase{chats: chats}

	u.nameUntitled(context.Background(), chat.Conversation{ID: "c1"}, "Arma un landing")
	if len(chats.written) != 1 || chats.written[0].Title == nil || *chats.written[0].Title != "Arma un landing" {
		t.Fatalf("untitled conversation: written = %+v", chats.written)
	}

	named := "Mi chat"
	u.nameUntitled(context.Background(), chat.Conversation{ID: "c2", Title: &named}, "otra cosa")
	if len(chats.written) != 1 {
		t.Errorf("renamed a conversation that already had a title")
	}
}
