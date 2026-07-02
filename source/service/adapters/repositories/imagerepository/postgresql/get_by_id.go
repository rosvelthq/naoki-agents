package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/image"
)

const selectColumns = `id, owner_kind, owner_id, bucket, object_path, content_type, size_bytes, checksum, uploaded_by, created_at`

func (r *Repository) GetByID(ctx context.Context, id string) (*image.Image, error) {
	if id == "" {
		return nil, errors.New("id is required")
	}
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+selectColumns+`
		 FROM med_images
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	img, err := scanImage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query image: %w", err)
	}
	return &img, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanImage(s scanner) (image.Image, error) {
	var (
		img  image.Image
		kind string
	)
	if err := s.Scan(
		&img.ID, &kind, &img.Owner.ID, &img.Bucket, &img.ObjectPath,
		&img.ContentType, &img.Size, &img.Checksum, &img.UploadedBy, &img.CreatedAt,
	); err != nil {
		return image.Image{}, err
	}
	img.Owner.Kind = image.OwnerKind(kind)
	return img, nil
}
