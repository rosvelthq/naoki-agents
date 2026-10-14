package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) AddRelation(ctx context.Context, rel ticket.Relation) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO tkt_relations (organization_id, from_ticket_id, to_ticket_id, type, turn_id, created_at)
		 VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, now())
		 RETURNING id`,
		r.org.ID(), rel.FromTicketID, rel.ToTicketID, string(rel.Type), rel.TurnID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert relation: %w", err)
	}
	return id, nil
}

// LinkChildren creates one CHILD_OF row per child id atomically (a
// single multi-row INSERT). No-op when childIDs is empty.
func (r *Repository) LinkChildren(ctx context.Context, parentID string, childIDs []string) error {
	if len(childIDs) == 0 {
		return nil
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_relations (organization_id, from_ticket_id, to_ticket_id, type, created_at)
		 SELECT $1, child_id::uuid, $2::uuid, 'CHILD_OF', now()
		 FROM unnest($3::uuid[]) AS child_id`,
		r.org.ID(), parentID, pq.Array(childIDs),
	)
	if err != nil {
		return fmt.Errorf("link children: %w", err)
	}
	return nil
}

func (r *Repository) GetRelationByID(ctx context.Context, id string) (*ticket.Relation, error) {
	var rel ticket.Relation
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, from_ticket_id, to_ticket_id, type, COALESCE(turn_id::text, ''), created_at
		 FROM tkt_relations WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	).Scan(&rel.ID, &rel.OrganizationID, &rel.FromTicketID, &rel.ToTicketID, &rel.Type, &rel.TurnID, &rel.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get relation: %w", err)
	}
	return &rel, nil
}

func (r *Repository) RemoveRelation(ctx context.Context, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `DELETE FROM tkt_relations WHERE organization_id = $1 AND id = $2`, r.org.ID(), id)
	if err != nil {
		return fmt.Errorf("delete relation: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("relation not found: %s", id)
	}
	return nil
}

func (r *Repository) ListRelations(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, from_ticket_id, to_ticket_id, type, COALESCE(turn_id::text, ''), created_at, count(*) OVER() AS total
		 FROM tkt_relations
		 WHERE organization_id = $1 AND (from_ticket_id = $2 OR to_ticket_id = $2)
		 ORDER BY created_at ASC, id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query relations: %w", err)
	}
	defer rows.Close()

	var items []ticket.Relation
	var total int
	for rows.Next() {
		var rel ticket.Relation
		if err := rows.Scan(&rel.ID, &rel.OrganizationID, &rel.FromTicketID, &rel.ToTicketID, &rel.Type, &rel.TurnID, &rel.CreatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("scan relation: %w", err)
		}
		items = append(items, rel)
	}
	return items, total, rows.Err()
}

func (r *Repository) ListChildren(ctx context.Context, parentID string) ([]ticket.Relation, error) {
	return r.listRelationsByQuery(ctx,
		`SELECT id, organization_id, from_ticket_id, to_ticket_id, type, COALESCE(turn_id::text, ''), created_at
		 FROM tkt_relations
		 WHERE organization_id = $1 AND type = 'CHILD_OF' AND to_ticket_id = $2
		 ORDER BY created_at ASC`,
		parentID,
	)
}

func (r *Repository) ListBlockers(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	return r.listRelationsByQuery(ctx,
		`SELECT id, organization_id, from_ticket_id, to_ticket_id, type, COALESCE(turn_id::text, ''), created_at
		 FROM tkt_relations
		 WHERE organization_id = $1 AND type = 'BLOCKED_BY' AND from_ticket_id = $2
		 ORDER BY created_at ASC`,
		ticketID,
	)
}

func (r *Repository) ListBlockedBy(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	return r.listRelationsByQuery(ctx,
		`SELECT id, organization_id, from_ticket_id, to_ticket_id, type, COALESCE(turn_id::text, ''), created_at
		 FROM tkt_relations
		 WHERE organization_id = $1 AND type = 'BLOCKED_BY' AND to_ticket_id = $2
		 ORDER BY created_at ASC`,
		ticketID,
	)
}

func (r *Repository) listRelationsByQuery(ctx context.Context, query string, arg string) ([]ticket.Relation, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, r.org.ID(), arg)
	if err != nil {
		return nil, fmt.Errorf("query relations: %w", err)
	}
	defer rows.Close()

	var items []ticket.Relation
	for rows.Next() {
		var rel ticket.Relation
		if err := rows.Scan(&rel.ID, &rel.OrganizationID, &rel.FromTicketID, &rel.ToTicketID, &rel.Type, &rel.TurnID, &rel.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan relation: %w", err)
		}
		items = append(items, rel)
	}
	return items, rows.Err()
}
