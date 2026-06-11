package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) LinkSkill(ctx context.Context, organizationID, agentID, skillID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO org_agent_skills (organization_id, agent_id, skill_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (agent_id, skill_id) DO NOTHING`,
		organizationID, agentID, skillID,
	)
	if err != nil {
		return fmt.Errorf("link agent skill: %w", err)
	}
	return nil
}

func (r *Repository) UnlinkSkill(ctx context.Context, agentID, skillID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_agent_skills WHERE agent_id = $1 AND skill_id = $2`,
		agentID, skillID,
	)
	if err != nil {
		return fmt.Errorf("unlink agent skill: %w", err)
	}
	return nil
}

func (r *Repository) ListSkillIDs(ctx context.Context, agentID string) ([]string, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT skill_id FROM org_agent_skills WHERE agent_id = $1 ORDER BY created_at ASC`,
		agentID,
	)
	if err != nil {
		return nil, fmt.Errorf("query agent skills: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan skill id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
