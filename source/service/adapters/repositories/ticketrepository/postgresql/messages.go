package postgresql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

const (
	legacyPageRows = 200
)

func (r *Repository) CreateMessage(ctx context.Context, m ticket.Message) (string, time.Time, error) {
	if r.conversations == nil {
		return "", time.Time{}, fmt.Errorf("create message: conversations service is required")
	}
	// One indexed lookup of the open turn, not the history: this runs on every
	// agent write.
	state, err := r.conversations.ThreadState(ctx, conversations.GetThread{
		OrganizationID: r.org.ID(), ThreadID: m.ThreadID,
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create message thread state: %w", err)
	}
	row, err := conversationsbridge.TicketToNew(m, conversationsbridge.TurnID(m.ParentMessageID, state.OpenTurnID))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create message: %w", err)
	}
	created, err := r.conversations.Append(ctx, conversations.Append{
		OrganizationID: r.org.ID(), ThreadID: m.ThreadID,
		Messages: []conversations.NewMessage{row}, Queue: m.DeferPublish,
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create message: %w", err)
	}
	if len(created) != 1 {
		return "", time.Time{}, fmt.Errorf("create message: append returned %d rows", len(created))
	}
	return created[0].ID, created[0].CreatedAt, nil
}

func (r *Repository) UpdateMessageContent(ctx context.Context, messageID, content string) error {
	row, err := r.message(ctx, messageID)
	if err != nil {
		return fmt.Errorf("update message content: %w", err)
	}
	payload, err := conversationsbridge.ReplaceText(row, content)
	if err != nil {
		return fmt.Errorf("update message content: %w", err)
	}
	_, err = r.conversations.ReplacePayload(ctx, conversations.ReplacePayload{
		OrganizationID: r.org.ID(), MessageID: messageID, Payload: payload,
	})
	if err != nil {
		return fmt.Errorf("update message content: %w", err)
	}
	return nil
}

func (r *Repository) UpdateUserMessageContent(ctx context.Context, messageID, content string) error {
	row, err := r.message(ctx, messageID)
	if err != nil {
		return fmt.Errorf("update user message content: %w", err)
	}
	if row.AccountID == nil || *row.AccountID == "" {
		return fmt.Errorf("update user message content: message has no account author")
	}
	_, err = r.conversations.EditUserMessage(ctx, conversations.EditUserMessage{
		OrganizationID: r.org.ID(), MessageID: messageID, AccountID: *row.AccountID, Text: content,
	})
	if err != nil {
		return fmt.Errorf("update user message content: %w", err)
	}
	return nil
}

func (r *Repository) DeleteUserMessage(ctx context.Context, messageID string) error {
	row, err := r.message(ctx, messageID)
	if err != nil {
		return fmt.Errorf("delete user message: %w", err)
	}
	if row.AccountID == nil || *row.AccountID == "" {
		return fmt.Errorf("delete user message: message has no account author")
	}
	if err := r.conversations.DeleteUserMessage(ctx, conversations.DeleteUserMessage{
		OrganizationID: r.org.ID(), MessageID: messageID, AccountID: *row.AccountID,
	}); err != nil {
		return fmt.Errorf("delete user message: %w", err)
	}
	return nil
}

func (r *Repository) PublishMessages(ctx context.Context, messageIDs []string, _ time.Time) error {
	if len(messageIDs) == 0 {
		return nil
	}
	first, err := r.message(ctx, messageIDs[0])
	if err != nil {
		return fmt.Errorf("publish messages: %w", err)
	}
	if _, err := r.conversations.Publish(ctx, conversations.Publish{
		OrganizationID: r.org.ID(), ThreadID: first.ThreadID, MessageIDs: messageIDs,
	}); err != nil {
		return fmt.Errorf("publish messages: %w", err)
	}
	return nil
}

func (r *Repository) GetMessageByID(ctx context.Context, id string) (*ticket.Message, error) {
	row, err := r.message(ctx, id)
	if errors.Is(err, conversations.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	rows, threadType, err := r.allRows(ctx, row.ThreadID)
	if err != nil {
		return nil, err
	}
	projected, err := conversationsbridge.TicketRows(rows, threadType)
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	for i := range projected {
		if projected[i].ID == id {
			return &projected[i], nil
		}
	}
	return nil, nil
}

func (r *Repository) ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
	rows, threadType, err := r.allRows(ctx, threadID)
	if err != nil {
		return nil, 0, err
	}
	projected, err := conversationsbridge.TicketRows(rows, threadType)
	if err != nil {
		return nil, 0, fmt.Errorf("list messages: %w", err)
	}
	// Offset and total belong to the legacy projection, not flat rows. This
	// transition path therefore projects the whole thread before slicing.
	total := len(projected)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return nil, total, nil
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return projected[offset:end], total, nil
}

func (r *Repository) message(ctx context.Context, id string) (conversations.Message, error) {
	if r.conversations == nil {
		return conversations.Message{}, fmt.Errorf("conversations service is required")
	}
	return r.conversations.GetMessage(ctx, conversations.GetMessage{OrganizationID: r.org.ID(), MessageID: id})
}

func (r *Repository) allRows(ctx context.Context, threadID string) ([]conversations.Message, conversations.ThreadType, error) {
	if r.conversations == nil {
		return nil, "", fmt.Errorf("conversations service is required")
	}
	thread, err := r.conversations.GetThread(ctx, conversations.GetThread{OrganizationID: r.org.ID(), ThreadID: threadID})
	if err != nil {
		return nil, "", fmt.Errorf("get message thread: %w", err)
	}
	var rows []conversations.Message
	var after int64
	for {
		page, err := r.conversations.List(ctx, conversations.List{
			OrganizationID: r.org.ID(), ThreadID: threadID, AfterPosition: after, Limit: legacyPageRows,
		})
		if err != nil {
			return nil, "", fmt.Errorf("list messages: %w", err)
		}
		rows = append(rows, page.Messages...)
		if page.Next == 0 {
			break
		}
		after = page.Next
	}
	queued, err := r.conversations.Queued(ctx, conversations.Queued{OrganizationID: r.org.ID(), ThreadID: threadID})
	if err != nil {
		return nil, "", fmt.Errorf("list queued messages: %w", err)
	}
	rows = append(rows, queued...)
	return rows, thread.Type, nil
}
