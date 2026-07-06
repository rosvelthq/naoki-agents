// Package postgresql implements output.ObjectRepository over stg_objects.
package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.ObjectRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const selectColumns = `id, bucket_id, organization_id, object_key, content_type, size_bytes, checksum, uploaded_by, created_at`

func scanObject(row interface {
	Scan(dest ...any) error
}) (storageobject.Object, error) {
	var (
		o          storageobject.Object
		orgID      sql.NullString
		uploadedBy sql.NullString
	)
	if err := row.Scan(&o.ID, &o.BucketID, &orgID, &o.ObjectKey, &o.ContentType, &o.SizeBytes, &o.Checksum, &uploadedBy, &o.CreatedAt); err != nil {
		return storageobject.Object{}, err
	}
	o.OrganizationID = orgID.String
	o.UploadedBy = uploadedBy.String
	return o, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Create inserts the row, building object_key = keyPrefix || '/' || <id> in a
// single statement so the key always embeds the generated id (D-12).
func (r *Repository) Create(ctx context.Context, keyPrefix string, obj storageobject.Object) (storageobject.Object, error) {
	created, err := scanObject(r.pg.Conn(ctx).QueryRowContext(ctx,
		`WITH gen AS (SELECT uuidv7() AS id)
		 INSERT INTO stg_objects
		     (id, bucket_id, organization_id, object_key, content_type, size_bytes, checksum, uploaded_by)
		 SELECT gen.id, $1, $2, $3 || '/' || gen.id::text, $4, $5, $6, $7
		 FROM gen
		 RETURNING `+selectColumns,
		obj.BucketID, nullable(obj.OrganizationID), keyPrefix, obj.ContentType, obj.SizeBytes, obj.Checksum, nullable(obj.UploadedBy),
	))
	if err != nil {
		return storageobject.Object{}, fmt.Errorf("insert object: %w", err)
	}
	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (storageobject.Object, error) {
	o, err := scanObject(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM stg_objects WHERE id = $1`, id))
	if err == sql.ErrNoRows {
		return storageobject.Object{}, storageobject.ErrObjectNotFound
	}
	if err != nil {
		return storageobject.Object{}, fmt.Errorf("query object by id: %w", err)
	}
	return o, nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM stg_objects WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func (r *Repository) ListCreatedBefore(ctx context.Context, cutoff time.Time, limit int) ([]storageobject.Object, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+selectColumns+` FROM stg_objects
		 WHERE created_at < $1
		 ORDER BY created_at ASC
		 LIMIT $2`,
		cutoff, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query objects created before: %w", err)
	}
	defer rows.Close()

	var objects []storageobject.Object
	for rows.Next() {
		o, err := scanObject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan object: %w", err)
		}
		objects = append(objects, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate objects: %w", err)
	}
	return objects, nil
}

func (r *Repository) ExistsByObjectKey(ctx context.Context, objectKey string) (bool, error) {
	var exists bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM stg_objects WHERE object_key = $1)`,
		objectKey,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("exists object by key: %w", err)
	}
	return exists, nil
}
