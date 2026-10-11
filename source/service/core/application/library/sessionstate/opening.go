package sessionstate

import (
	"context"

	"naokiagents/services/conversations"
)

// OpeningReader loads conversation rows (for the first user message on a thread).
type OpeningReader interface {
	List(ctx context.Context, q conversations.List) (conversations.Page, error)
}

// OpeningMessage is the text of the thread's first user row: a session named
// after it was named automatically. Best effort — empty when unreadable.
func OpeningMessage(ctx context.Context, history OpeningReader, orgID, threadID string) string {
	const pageSize = 20
	var after int64
	for range 5 {
		page, err := history.List(ctx, conversations.List{
			OrganizationID: orgID, ThreadID: threadID, AfterPosition: after, Limit: pageSize,
		})
		if err != nil {
			return ""
		}
		for _, row := range page.Messages {
			if row.Type != conversations.TypeUser {
				continue
			}
			var view conversations.UserView
			if err := row.Payload.DecodeView(&view); err != nil {
				return ""
			}
			return view.Text
		}
		if page.Next == 0 {
			return ""
		}
		after = page.Next
	}
	return ""
}
