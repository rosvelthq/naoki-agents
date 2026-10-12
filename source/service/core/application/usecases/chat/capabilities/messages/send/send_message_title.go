package send

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"naokiagents/service/core/domain/chat"
)

// hiddenDirectives is the block the app prepends to a message and never shows.
var hiddenDirectives = regexp.MustCompile(`(?is)<naoki-directives\b[^>]*>.*?</naoki-directives>\s*`)

const maxTitleRunes = 80

// conversationTitle is the first line the person typed, clipped. Empty when the
// message has no visible text (attachments only).
func conversationTitle(content string) string {
	visible := strings.TrimSpace(hiddenDirectives.ReplaceAllString(content, ""))
	line, _, _ := strings.Cut(visible, "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= maxTitleRunes {
		return line
	}
	r := []rune(line)
	return strings.TrimSpace(string(r[:maxTitleRunes-1])) + "…"
}

// nameUntitled gives a conversation without a title the first message it was
// sent. A conversation created without one otherwise reads "New chat" in the
// history forever. Best effort: a failed write never fails the turn.
func (u *UseCase) nameUntitled(ctx context.Context, conv chat.Conversation, content string) {
	if conv.Title != nil && strings.TrimSpace(*conv.Title) != "" {
		return
	}
	title := conversationTitle(content)
	if title == "" {
		return
	}
	if err := u.chats.UpdateConversation(ctx, chat.Conversation{
		ID:         conv.ID,
		Title:      &title,
		ArchivedAt: conv.ArchivedAt,
	}); err != nil {
		slog.WarnContext(ctx, "chat conversation title not recorded", "conversation", conv.ID, "err", err)
	}
}
