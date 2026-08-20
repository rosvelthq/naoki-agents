package postgresql

import (
	"context"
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
	conn := r.pg.Conn(ctx)
	for _, att := range attachments {
		_, err := conn.ExecContext(ctx, `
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

func (r *Repository) ListByMessageIDs(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error) {
	if len(messageIDs) == 0 {
		return map[string][]thread.MessageAttachment{}, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT a.id, a.organization_id, a.message_id, a.object_id, o.content_type,
		       a.purpose, a.position
		FROM thr_message_attachments a
		JOIN stg_objects o ON o.id = a.object_id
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
			&att.ID, &att.OrganizationID, &att.MessageID, &att.ObjectID, &att.ContentType,
			&att.Purpose, &att.Position,
		); err != nil {
			return nil, fmt.Errorf("scan message attachment: %w", err)
		}
		out[att.MessageID] = append(out[att.MessageID], att)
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
