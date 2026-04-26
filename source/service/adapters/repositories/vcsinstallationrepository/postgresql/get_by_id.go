package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/vcs"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*vcs.Installation, error) {
	return r.scanOne(ctx, `id = $1`, id)
}

func (r *Repository) GetByInstallationRID(ctx context.Context, provider vcs.ProviderKind, installationRID string) (*vcs.Installation, error) {
	return r.scanOne(ctx, `provider = $1 AND installation_rid = $2`, string(provider), installationRID)
}

func (r *Repository) scanOne(ctx context.Context, where string, args ...any) (*vcs.Installation, error) {
	var (
		inst        vcs.Installation
		provider    string
		accountType string
		status      string
		installedBy sql.NullString
	)
	q := `SELECT id, provider, installation_rid, account_rid, account_login, account_type, status, installed_by_user_id, created_at, updated_at
	      FROM vcs_installations WHERE ` + where
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, args...).Scan(
		&inst.ID, &provider, &inst.InstallationRID,
		&inst.AccountRID, &inst.AccountLogin, &accountType,
		&status, &installedBy,
		&inst.CreatedAt, &inst.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query vcs installation: %w", err)
	}
	inst.Provider = vcs.ProviderKind(provider)
	inst.AccountType = vcs.AccountType(accountType)
	inst.Status = vcs.InstallationStatus(status)
	if installedBy.Valid {
		v := installedBy.String
		inst.InstalledByUserID = &v
	}
	return &inst, nil
}
