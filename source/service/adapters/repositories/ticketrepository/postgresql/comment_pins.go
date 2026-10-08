package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/commentpin"
)

func (r *Repository) CreateCommentPin(ctx context.Context, p commentpin.Pin) (string, time.Time, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("begin create comment pin: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var id string
	var createdAt time.Time
	err = tx.QueryRowContext(ctx,
		`INSERT INTO tkt_comment_pins (
			organization_id, ticket_id, route, endpoint, context, selector, label,
			anchor_x, anchor_y, page_x, page_y, resolved, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			 RETURNING id, created_at`,
		r.org.ID(), p.TicketID, p.Route, nullableString(p.Endpoint), p.Context, p.Selector, p.Label,
		p.AnchorX, p.AnchorY, p.PageX, p.PageY, p.Resolved, nullableString(p.CreatedBy),
	).Scan(&id, &createdAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert tkt_comment_pins: %w", err)
	}

	for _, msg := range p.Messages {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tkt_comment_pin_messages (organization_id, pin_id, text, created_by)
			 VALUES ($1, $2, $3, $4)`,
			r.org.ID(), id, msg.Text, nullableString(msg.CreatedBy),
		); err != nil {
			return "", time.Time{}, fmt.Errorf("insert tkt_comment_pin_messages: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", time.Time{}, fmt.Errorf("commit create comment pin: %w", err)
	}
	committed = true
	return id, createdAt, nil
}

func (r *Repository) GetCommentPinByID(ctx context.Context, id string) (*commentpin.Pin, error) {
	pin, err := scanCommentPin(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, ticket_id, route, endpoint, context, selector, label,
		        anchor_x, anchor_y, page_x, page_y, resolved, created_by, created_at, updated_at
		 FROM tkt_comment_pins
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	), nil)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get comment pin: %w", err)
	}
	msgs, err := r.listCommentPinMessages(ctx, []string{pin.ID})
	if err != nil {
		return nil, err
	}
	pin.Messages = msgs[pin.ID]
	return &pin, nil
}

func (r *Repository) ListCommentPins(ctx context.Context, ticketID string, offset, limit int) ([]commentpin.Pin, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_id, route, endpoint, context, selector, label,
		        anchor_x, anchor_y, page_x, page_y, resolved, created_by, created_at, updated_at,
		        count(*) OVER() AS total
		 FROM tkt_comment_pins
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at ASC, id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query comment pins: %w", err)
	}
	defer rows.Close()

	var pins []commentpin.Pin
	var ids []string
	var total int
	for rows.Next() {
		pin, err := scanCommentPin(rows, &total)
		if err != nil {
			return nil, 0, fmt.Errorf("scan comment pin: %w", err)
		}
		pins = append(pins, pin)
		ids = append(ids, pin.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	msgs, err := r.listCommentPinMessages(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range pins {
		pins[i].Messages = msgs[pins[i].ID]
	}
	return pins, total, nil
}

func (r *Repository) SetCommentPinResolved(ctx context.Context, id string, resolved bool) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_comment_pins
		 SET resolved = $3, updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id, resolved,
	)
	if err != nil {
		return fmt.Errorf("update comment pin resolved: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update comment pin resolved rows: %w", err)
	}
	if n == 0 {
		return commentpin.ErrPinNotFound
	}
	return nil
}

func (r *Repository) DeleteCommentPin(ctx context.Context, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM tkt_comment_pins WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	if err != nil {
		return fmt.Errorf("delete comment pin: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete comment pin rows: %w", err)
	}
	if n == 0 {
		return commentpin.ErrPinNotFound
	}
	return nil
}

func (r *Repository) CreateCommentPinMessage(ctx context.Context, m commentpin.Message) (string, time.Time, error) {
	var id string
	var createdAt time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_comment_pin_messages (organization_id, pin_id, text, created_by)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		r.org.ID(), m.PinID, m.Text, nullableString(m.CreatedBy),
	).Scan(&id, &createdAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert comment pin message: %w", err)
	}
	// Touch the parent pin so ordering/updated_at reflects the new activity.
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE tkt_comment_pins SET updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), m.PinID,
	); err != nil {
		return "", time.Time{}, fmt.Errorf("touch comment pin: %w", err)
	}
	return id, createdAt, nil
}

// listCommentPinMessages batch-loads messages for the given pin ids, grouped by
// pin id and ordered oldest first.
func (r *Repository) listCommentPinMessages(ctx context.Context, pinIDs []string) (map[string][]commentpin.Message, error) {
	out := make(map[string][]commentpin.Message)
	if len(pinIDs) == 0 {
		return out, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, pin_id, text, created_by, created_at
		 FROM tkt_comment_pin_messages
		 WHERE organization_id = $1 AND pin_id = ANY($2)
		 ORDER BY created_at ASC, id`,
		r.org.ID(), pq.Array(pinIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("query comment pin messages: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			msg       commentpin.Message
			createdBy sql.NullString
		)
		if err := rows.Scan(&msg.ID, &msg.PinID, &msg.Text, &createdBy, &msg.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan comment pin message: %w", err)
		}
		if createdBy.Valid {
			msg.CreatedBy = &createdBy.String
		}
		out[msg.PinID] = append(out[msg.PinID], msg)
	}
	return out, rows.Err()
}

func scanCommentPin(row interface {
	Scan(dest ...any) error
}, total *int) (commentpin.Pin, error) {
	var (
		pin         commentpin.Pin
		endpoint    sql.NullString
		contextJSON []byte
		createdBy   sql.NullString
		updatedAt   sql.NullTime
	)
	dest := []any{
		&pin.ID,
		&pin.OrganizationID,
		&pin.TicketID,
		&pin.Route,
		&endpoint,
		&contextJSON,
		&pin.Selector,
		&pin.Label,
		&pin.AnchorX,
		&pin.AnchorY,
		&pin.PageX,
		&pin.PageY,
		&pin.Resolved,
		&createdBy,
		&pin.CreatedAt,
		&updatedAt,
	}
	if total != nil {
		dest = append(dest, total)
	}
	if err := row.Scan(dest...); err != nil {
		return commentpin.Pin{}, err
	}
	if createdBy.Valid {
		pin.CreatedBy = &createdBy.String
	}
	if endpoint.Valid {
		pin.Endpoint = &endpoint.String
	}
	if len(contextJSON) > 0 {
		var context commentpin.Context
		if err := json.Unmarshal(contextJSON, &context); err != nil {
			return commentpin.Pin{}, fmt.Errorf("scan comment pin context: %w", err)
		}
		pin.Context = &context
	}
	if updatedAt.Valid {
		pin.UpdatedAt = updatedAt.Time
	}
	return pin, nil
}
