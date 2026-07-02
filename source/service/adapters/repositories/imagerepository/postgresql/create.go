package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/image"
)

func (r *Repository) Create(ctx context.Context, img image.Image) (string, error) {
	if img.Owner.Kind == "" || img.Owner.ID == "" {
		return "", errors.New("owner kind and id are required")
	}
	if img.Bucket == "" || img.ContentType == "" {
		return "", errors.New("bucket and content type are required")
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO med_images
		    (organization_id, owner_kind, owner_id, bucket, content_type, size_bytes, checksum, uploaded_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		 RETURNING id`,
		r.org.ID(), string(img.Owner.Kind), img.Owner.ID, img.Bucket,
		img.ContentType, img.Size, img.Checksum, img.UploadedBy,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert image: %w", err)
	}
	return id, nil
}
