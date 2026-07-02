package postgresql

import (
	"context"
	"errors"
	"fmt"
)

func (r *Repository) Delete(ctx context.Context, id string) error {
	if id == "" {
		return errors.New("id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM med_images
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	return nil
}
