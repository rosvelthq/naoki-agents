package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) EnqueueInbound(ctx context.Context, in ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" && len(in.AttachmentIDs) == 0 {
		return nil, fmt.Errorf("enqueue session inbound: content or attachments required")
	}
	if in.Delivery != ticket.SessionInboundNextIteration && in.Delivery != ticket.SessionInboundAfterTurn {
		return nil, fmt.Errorf("enqueue session inbound: invalid delivery %q", in.Delivery)
	}

	var model any
	if strings.TrimSpace(in.Model) != "" {
		model = strings.TrimSpace(in.Model)
	}
	var messageID any
	if strings.TrimSpace(in.MessageID) != "" {
		messageID = strings.TrimSpace(in.MessageID)
	}
	ids := in.AttachmentIDs
	if ids == nil {
		ids = []string{}
	}

	row := ticket.SessionInbound{}
	var modelNull sql.NullString
	var messageIDNull sql.NullString
	var consumedAt sql.NullTime
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `
		INSERT INTO tkt_session_inbound (
			organization_id, ticket_id, account_id, delivery, content, model,
			attachment_ids, message_id, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7::uuid[], $8, 'pending')
		RETURNING id, organization_id, ticket_id, account_id, delivery, content, model,
			attachment_ids, message_id, status, created_at, consumed_at
	`, r.org.ID(), in.TicketID, in.AccountID, string(in.Delivery), content, model,
		pq.Array(ids), messageID,
	).Scan(
		&row.ID, &row.OrganizationID, &row.TicketID, &row.AccountID, &row.Delivery, &row.Content,
		&modelNull, pq.Array(&row.AttachmentIDs), &messageIDNull, &row.Status, &row.CreatedAt, &consumedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("enqueue session inbound: %w", err)
	}
	applyInboundNulls(&row, modelNull, messageIDNull, consumedAt)
	return &row, nil
}

func (r *Repository) GetInboundByID(ctx context.Context, inboundID string) (*ticket.SessionInbound, error) {
	row := ticket.SessionInbound{}
	var modelNull sql.NullString
	var messageIDNull sql.NullString
	var consumedAt sql.NullTime
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `
		SELECT id, organization_id, ticket_id, account_id, delivery, content, model,
			attachment_ids, message_id, status, created_at, consumed_at
		FROM tkt_session_inbound
		WHERE organization_id = $1 AND id = $2
	`, r.org.ID(), inboundID).Scan(
		&row.ID, &row.OrganizationID, &row.TicketID, &row.AccountID, &row.Delivery, &row.Content,
		&modelNull, pq.Array(&row.AttachmentIDs), &messageIDNull, &row.Status, &row.CreatedAt, &consumedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get session inbound: %w", err)
	}
	applyInboundNulls(&row, modelNull, messageIDNull, consumedAt)
	return &row, nil
}

func (r *Repository) ClaimInboundPending(
	ctx context.Context,
	ticketID string,
	delivery ticket.SessionInboundDelivery,
) ([]ticket.SessionInbound, error) {
	return r.claimInboundPending(ctx, ticketID, &delivery)
}

func (r *Repository) ClaimAllInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error) {
	return r.claimInboundPending(ctx, ticketID, nil)
}

func (r *Repository) claimInboundPending(
	ctx context.Context,
	ticketID string,
	delivery *ticket.SessionInboundDelivery,
) ([]ticket.SessionInbound, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim session inbound: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var (
		rows *sql.Rows
	)
	if delivery != nil {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, organization_id, ticket_id, account_id, delivery, content, model,
				attachment_ids, message_id, status, created_at, consumed_at
			FROM tkt_session_inbound
			WHERE organization_id = $1
			  AND ticket_id = $2
			  AND delivery = $3
			  AND status = 'pending'
			ORDER BY created_at ASC, id ASC
			FOR UPDATE
		`, r.org.ID(), ticketID, string(*delivery))
	} else {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, organization_id, ticket_id, account_id, delivery, content, model,
				attachment_ids, message_id, status, created_at, consumed_at
			FROM tkt_session_inbound
			WHERE organization_id = $1
			  AND ticket_id = $2
			  AND status = 'pending'
			ORDER BY created_at ASC, id ASC
			FOR UPDATE
		`, r.org.ID(), ticketID)
	}
	if err != nil {
		return nil, fmt.Errorf("select session inbound: %w", err)
	}
	defer rows.Close()

	out, err := scanInboundRows(rows)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit empty claim session inbound: %w", err)
		}
		committed = true
		return nil, nil
	}

	ids := make([]string, len(out))
	now := time.Now().UTC()
	for i := range out {
		ids[i] = out[i].ID
		out[i].Status = ticket.SessionInboundConsumed
		t := now
		out[i].ConsumedAt = &t
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tkt_session_inbound
		SET status = 'consumed', consumed_at = $3
		WHERE organization_id = $1 AND id = ANY($2::uuid[])
	`, r.org.ID(), pq.Array(ids), now); err != nil {
		return nil, fmt.Errorf("consume session inbound: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim session inbound: %w", err)
	}
	committed = true
	return out, nil
}

func (r *Repository) ListInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT id, organization_id, ticket_id, account_id, delivery, content, model,
			attachment_ids, message_id, status, created_at, consumed_at
		FROM tkt_session_inbound
		WHERE organization_id = $1
		  AND ticket_id = $2
		  AND status = 'pending'
		ORDER BY created_at ASC, id ASC
	`, r.org.ID(), ticketID)
	if err != nil {
		return nil, fmt.Errorf("list session inbound: %w", err)
	}
	defer rows.Close()
	return scanInboundRows(rows)
}

func (r *Repository) SetPendingInboundDelivery(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) (int, error) {
	if delivery != ticket.SessionInboundNextIteration && delivery != ticket.SessionInboundAfterTurn {
		return 0, fmt.Errorf("set pending inbound delivery: invalid %q", delivery)
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE tkt_session_inbound
		SET delivery = $3
		WHERE organization_id = $1 AND ticket_id = $2 AND status = 'pending'
	`, r.org.ID(), ticketID, string(delivery))
	if err != nil {
		return 0, fmt.Errorf("set pending inbound delivery: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (r *Repository) UpdateInboundPending(ctx context.Context, inboundID, content string, attachmentIDs *[]string) (*ticket.SessionInbound, error) {
	content = strings.TrimSpace(content)
	if attachmentIDs != nil {
		ids := *attachmentIDs
		if ids == nil {
			ids = []string{}
		}
		if content == "" && len(ids) == 0 {
			return nil, fmt.Errorf("update session inbound: content or attachments required")
		}
		row := ticket.SessionInbound{}
		var modelNull sql.NullString
		var messageIDNull sql.NullString
		var consumedAt sql.NullTime
		err := r.pg.Conn(ctx).QueryRowContext(ctx, `
			UPDATE tkt_session_inbound
			SET content = $3, attachment_ids = $4::uuid[]
			WHERE organization_id = $1 AND id = $2 AND status = 'pending'
			RETURNING id, organization_id, ticket_id, account_id, delivery, content, model,
				attachment_ids, message_id, status, created_at, consumed_at
		`, r.org.ID(), inboundID, content, pq.Array(ids)).Scan(
			&row.ID, &row.OrganizationID, &row.TicketID, &row.AccountID, &row.Delivery, &row.Content,
			&modelNull, pq.Array(&row.AttachmentIDs), &messageIDNull, &row.Status, &row.CreatedAt, &consumedAt,
		)
		if err == sql.ErrNoRows {
			return nil, ticket.ErrInboundNotPending
		}
		if err != nil {
			return nil, fmt.Errorf("update session inbound: %w", err)
		}
		applyInboundNulls(&row, modelNull, messageIDNull, consumedAt)
		return &row, nil
	}
	if content == "" {
		return nil, fmt.Errorf("update session inbound: content required")
	}
	row := ticket.SessionInbound{}
	var modelNull sql.NullString
	var messageIDNull sql.NullString
	var consumedAt sql.NullTime
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `
		UPDATE tkt_session_inbound
		SET content = $3
		WHERE organization_id = $1 AND id = $2 AND status = 'pending'
		RETURNING id, organization_id, ticket_id, account_id, delivery, content, model,
			attachment_ids, message_id, status, created_at, consumed_at
	`, r.org.ID(), inboundID, content).Scan(
		&row.ID, &row.OrganizationID, &row.TicketID, &row.AccountID, &row.Delivery, &row.Content,
		&modelNull, pq.Array(&row.AttachmentIDs), &messageIDNull, &row.Status, &row.CreatedAt, &consumedAt,
	)
	if err == sql.ErrNoRows {
		return nil, ticket.ErrInboundNotPending
	}
	if err != nil {
		return nil, fmt.Errorf("update session inbound: %w", err)
	}
	applyInboundNulls(&row, modelNull, messageIDNull, consumedAt)
	return &row, nil
}

func (r *Repository) CancelInboundPending(ctx context.Context, inboundID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE tkt_session_inbound
		SET status = 'cancelled', consumed_at = now()
		WHERE organization_id = $1 AND id = $2 AND status = 'pending'
	`, r.org.ID(), inboundID)
	if err != nil {
		return fmt.Errorf("cancel session inbound: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ticket.ErrInboundNotPending
	}
	return nil
}

func (r *Repository) ListCancelledInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error) {
	return r.listInboundMessageIDsByStatus(ctx, ticketID, "cancelled")
}

func (r *Repository) ListPendingInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error) {
	return r.listInboundMessageIDsByStatus(ctx, ticketID, "pending")
}

func (r *Repository) listInboundMessageIDsByStatus(ctx context.Context, ticketID, status string) ([]string, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT message_id
		FROM tkt_session_inbound
		WHERE organization_id = $1
		  AND ticket_id = $2
		  AND status = $3
		  AND message_id IS NOT NULL
	`, r.org.ID(), ticketID, status)
	if err != nil {
		return nil, fmt.Errorf("list %s inbound message ids: %w", status, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan %s inbound message id: %w", status, err)
		}
		if id != "" {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

func scanInboundRows(rows *sql.Rows) ([]ticket.SessionInbound, error) {
	var out []ticket.SessionInbound
	for rows.Next() {
		var row ticket.SessionInbound
		var modelNull sql.NullString
		var messageIDNull sql.NullString
		var consumedAt sql.NullTime
		if err := rows.Scan(
			&row.ID, &row.OrganizationID, &row.TicketID, &row.AccountID, &row.Delivery, &row.Content,
			&modelNull, pq.Array(&row.AttachmentIDs), &messageIDNull, &row.Status, &row.CreatedAt, &consumedAt,
		); err != nil {
			return nil, fmt.Errorf("scan session inbound: %w", err)
		}
		applyInboundNulls(&row, modelNull, messageIDNull, consumedAt)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session inbound: %w", err)
	}
	return out, nil
}

func applyInboundNulls(row *ticket.SessionInbound, modelNull, messageIDNull sql.NullString, consumedAt sql.NullTime) {
	if modelNull.Valid {
		m := modelNull.String
		row.Model = &m
	}
	if messageIDNull.Valid {
		m := messageIDNull.String
		row.MessageID = &m
	}
	if consumedAt.Valid {
		t := consumedAt.Time
		row.ConsumedAt = &t
	}
}
