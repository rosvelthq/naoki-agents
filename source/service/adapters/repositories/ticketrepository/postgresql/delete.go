package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `DELETE FROM tkt_tickets WHERE organization_id = $1 AND id = $2`, r.org.ID(), id)
	if err != nil {
		return fmt.Errorf("delete ticket: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("ticket not found: %s", id)
	}
	return nil
}
