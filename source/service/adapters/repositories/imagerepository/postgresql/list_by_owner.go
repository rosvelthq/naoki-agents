package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/image"
)

func (r *Repository) ListByOwner(ctx context.Context, ref image.OwnerRef) ([]image.Image, error) {
	if ref.Kind == "" || ref.ID == "" {
		return nil, errors.New("owner kind and id are required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+selectColumns+`
		 FROM med_images
		 WHERE organization_id = $1 AND owner_kind = $2 AND owner_id = $3
		 ORDER BY created_at`,
		r.org.ID(), string(ref.Kind), ref.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("query images by owner: %w", err)
	}
	defer rows.Close()

	var out []image.Image
	for rows.Next() {
		img, err := scanImage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan image: %w", err)
		}
		out = append(out, img)
	}
	return out, rows.Err()
}
