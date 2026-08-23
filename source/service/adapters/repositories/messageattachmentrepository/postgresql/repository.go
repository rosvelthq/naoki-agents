package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/postgresql"
)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) Link(ctx context.Context, organizationID, messageID string, attachments []thread.MessageAttachment) error {
	if len(attachments) == 0 {
		return nil
	}
	run := func(q postgresql.Querier) error {
		for _, att := range attachments {
			_, err := q.ExecContext(ctx, `
				INSERT INTO thr_message_attachments
					(organization_id, message_id, object_id, purpose, position)
				VALUES ($1, $2, $3, $4, $5)`,
				organizationID, messageID, att.ObjectID, att.Purpose, att.Position,
			)
			if err != nil {
				return fmt.Errorf("insert message attachment: %w", err)
			}
		}
		return nil
	}
	if ambient, ok := r.pg.Conn(ctx).(*sql.Tx); ok {
		return run(ambient)
	}
	if len(attachments) == 1 {
		return run(r.pg.Conn(ctx))
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin attachment link tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := run(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit attachment link: %w", err)
	}
	return nil
}

func (r *Repository) DeleteByMessageID(ctx context.Context, organizationID, messageID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		DELETE FROM thr_message_attachments
		WHERE organization_id = $1 AND message_id = $2`,
		organizationID, messageID,
	)
	if err != nil {
		return fmt.Errorf("delete message attachments: %w", err)
	}
	return nil
}

func (r *Repository) ListByMessageIDs(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error) {
	if len(messageIDs) == 0 {
		return map[string][]thread.MessageAttachment{}, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT a.id, a.organization_id, a.message_id, a.object_id, a.purpose, a.position
		FROM thr_message_attachments a
		WHERE a.organization_id = $1 AND a.message_id = ANY($2)
		ORDER BY a.message_id, a.position`,
		r.org.ID(), pq.Array(messageIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("list message attachments: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]thread.MessageAttachment)
	for rows.Next() {
		var att thread.MessageAttachment
		if err := rows.Scan(
			&att.ID, &att.OrganizationID, &att.MessageID, &att.ObjectID,
			&att.Purpose, &att.Position,
		); err != nil {
			return nil, fmt.Errorf("scan message attachment: %w", err)
		}
		out[att.MessageID] = append(out[att.MessageID], att)
	}
	return out, rows.Err()
}

func (r *Repository) ListLinkedObjectIDs(ctx context.Context, organizationID string, objectIDs []string) ([]string, error) {
	if len(objectIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT object_id
		FROM thr_message_attachments
		WHERE organization_id = $1 AND object_id = ANY($2)`,
		organizationID, pq.Array(objectIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("list linked attachment objects: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan linked attachment object: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repository) UpdatePurpose(ctx context.Context, organizationID, objectID, purpose string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_message_attachments
		SET purpose = $4
		WHERE organization_id = $1 AND object_id = $2 AND purpose = $3`,
		organizationID, objectID, thread.AttachmentPurposeContext, purpose,
	)
	if err != nil {
		return fmt.Errorf("update attachment purpose: %w", err)
	}
	return nil
}
