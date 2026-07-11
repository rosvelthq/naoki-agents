package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) GetByTicketID(ctx context.Context, ticketID string) (*ticket.SessionState, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id, ticket_id,
		        current_send_id, current_send_account_id, current_send_started_at,
		        turn_count, chat_thread_id, worklog_thread_id,
		        created_at, updated_at
		 FROM tkt_session_state
		 WHERE organization_id = $1 AND ticket_id = $2`,
		r.org.ID(), ticketID,
	)

	var state ticket.SessionState
	var currentSendID sql.NullString
	var currentSendAccountID sql.NullString
	var currentSendStartedAt sql.NullTime
	var chatThreadID sql.NullString
	var worklogThreadID sql.NullString

	err := row.Scan(
		&state.OrganizationID,
		&state.TicketID,
		&currentSendID,
		&currentSendAccountID,
		&currentSendStartedAt,
		&state.TurnCount,
		&chatThreadID,
		&worklogThreadID,
		&state.CreatedAt,
		&state.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get session state: %w", err)
	}
	if currentSendID.Valid {
		state.CurrentSendID = &currentSendID.String
	}
	if currentSendAccountID.Valid {
		state.CurrentSendAccountID = &currentSendAccountID.String
	}
	if currentSendStartedAt.Valid {
		state.CurrentSendStartedAt = &currentSendStartedAt.Time
	}
	if chatThreadID.Valid {
		state.ChatThreadID = &chatThreadID.String
	}
	if worklogThreadID.Valid {
		state.WorklogThreadID = &worklogThreadID.String
	}
	return &state, nil
}
