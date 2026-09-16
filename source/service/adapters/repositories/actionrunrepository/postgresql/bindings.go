package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/actionrun"
)

const actionBindingColumns = `organization_id, project_id, action_kind, enabled, created_at, updated_at`

func (r *Repository) ListBindingsByProject(ctx context.Context, projectID string) ([]actionrun.Binding, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+actionBindingColumns+`
		 FROM nk_action_bindings
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY action_kind ASC`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list action bindings: %w", err)
	}
	defer rows.Close()

	var out []actionrun.Binding
	for rows.Next() {
		var b actionrun.Binding
		if err := rows.Scan(&b.OrganizationID, &b.ProjectID, &b.ActionKind, &b.Enabled, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan action binding: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Repository) GetBinding(ctx context.Context, projectID string, kind actionrun.ActionKind) (*actionrun.Binding, error) {
	var b actionrun.Binding
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+actionBindingColumns+`
		 FROM nk_action_bindings
		 WHERE organization_id = $1 AND project_id = $2 AND action_kind = $3`,
		r.org.ID(), projectID, string(kind),
	).Scan(&b.OrganizationID, &b.ProjectID, &b.ActionKind, &b.Enabled, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get action binding: %w", err)
	}
	return &b, nil
}

func (r *Repository) UpsertBinding(ctx context.Context, binding actionrun.Binding) (*actionrun.Binding, error) {
	var out actionrun.Binding
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO nk_action_bindings (organization_id, project_id, action_kind, enabled)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (organization_id, project_id, action_kind)
		 DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = now()
		 RETURNING `+actionBindingColumns,
		r.org.ID(), binding.ProjectID, string(binding.ActionKind), binding.Enabled,
	).Scan(&out.OrganizationID, &out.ProjectID, &out.ActionKind, &out.Enabled, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("upsert action binding: %w", err)
	}
	return &out, nil
}
