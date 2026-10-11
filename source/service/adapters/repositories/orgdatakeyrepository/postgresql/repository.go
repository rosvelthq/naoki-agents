package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.OrgDataKeyRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Get(ctx context.Context, organizationID string) (*output.OrgDataKey, error) {
	k := output.OrgDataKey{OrganizationID: organizationID}
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT wrapped_key, wrapper, key_ref, version
		 FROM sec_org_keys WHERE organization_id = $1`, organizationID,
	).Scan(&k.WrappedKey, &k.Wrapper, &k.KeyRef, &k.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get org data key: %w", err)
	}
	return &k, nil
}

func (r *Repository) Create(ctx context.Context, k output.OrgDataKey) (bool, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO sec_org_keys (organization_id, wrapped_key, wrapper, key_ref, version)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (organization_id) DO NOTHING`,
		k.OrganizationID, k.WrappedKey, k.Wrapper, k.KeyRef, k.Version,
	)
	if err != nil {
		return false, fmt.Errorf("create org data key: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}
