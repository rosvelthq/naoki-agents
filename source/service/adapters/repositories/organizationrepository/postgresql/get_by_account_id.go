package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetByAccountID(ctx context.Context, accountID string) (*organization.Organization, error) {
	var org organization.Organization
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT o.id, o.name, o.administrator_account_id
		 FROM organizations o
		 JOIN account_organizations ao ON ao.organization_id = o.id
		 WHERE ao.account_id = $1
		 LIMIT 1`,
		accountID,
	).Scan(&org.ID, &org.Name, &org.AdministratorAccount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query organization by account: %w", err)
	}
	return &org, nil
}
