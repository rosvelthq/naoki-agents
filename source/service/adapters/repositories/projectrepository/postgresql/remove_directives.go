package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveDirective(ctx context.Context, projectID, directiveID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_directives
		 WHERE project_id = $1 AND id = $2`,
		projectID, directiveID,
	)
	if err != nil {
		return fmt.Errorf("delete directive %s: %w", directiveID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete directive %s: %w", directiveID, err)
	}
	if n == 0 {
		return fmt.Errorf("directive not found: %s", directiveID)
	}
	return nil
}
