package postgresql

import (
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.ChatRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	if pg == nil || pg.DB == nil {
		panic("chatrepository: postgres client is required")
	}
	return &Repository{pg: pg, org: org}
}

func scanConversation(row interface {
	Scan(dest ...any) error
}) (chat.Conversation, error) {
	var conv chat.Conversation
	var title sql.NullString
	var archivedAt sql.NullTime
	var currentSendID sql.NullString
	var currentSendAccountID sql.NullString
	var currentSendStartedAt sql.NullTime
	if err := row.Scan(
		&conv.ID,
		&conv.OrganizationID,
		&title,
		&conv.CreatedBy,
		&conv.CreatedAt,
		&conv.UpdatedAt,
		&archivedAt,
		&currentSendID,
		&currentSendAccountID,
		&currentSendStartedAt,
	); err != nil {
		return chat.Conversation{}, err
	}
	if title.Valid {
		conv.Title = &title.String
	}
	if archivedAt.Valid {
		conv.ArchivedAt = &archivedAt.Time
	}
	if currentSendID.Valid {
		conv.CurrentSendID = &currentSendID.String
	}
	if currentSendAccountID.Valid {
		conv.CurrentSendAccountID = &currentSendAccountID.String
	}
	if currentSendStartedAt.Valid {
		conv.CurrentSendStartedAt = &currentSendStartedAt.Time
	}
	return conv, nil
}

func scanMessage(row interface {
	Scan(dest ...any) error
}) (chat.Message, error) {
	var msg chat.Message
	var accountID sql.NullString
	var content []byte
	if err := row.Scan(
		&msg.ID,
		&msg.OrganizationID,
		&msg.ConversationID,
		&msg.Position,
		&msg.Role,
		&accountID,
		&content,
		&msg.CreatedAt,
		&msg.Interrupted,
	); err != nil {
		return chat.Message{}, err
	}
	if accountID.Valid {
		msg.AccountID = &accountID.String
	}
	msg.Content = append(msg.Content[:0], content...)
	return msg, nil
}

func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func mapNoRows(err error) error {
	if err == nil {
		return nil
	}
	if err == sql.ErrNoRows {
		return chat.ErrNotFound
	}
	return err
}

func rowsAffectedErr(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return chat.ErrNotFound
	}
	return nil
}
