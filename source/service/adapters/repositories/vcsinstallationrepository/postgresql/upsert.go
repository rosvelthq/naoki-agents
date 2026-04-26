package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/vcs"
)

func (r *Repository) Upsert(ctx context.Context, inst vcs.Installation) (string, error) {
	var installedBy sql.NullString
	if inst.InstalledByUserID != nil {
		installedBy = sql.NullString{String: *inst.InstalledByUserID, Valid: true}
	}
	var id string
	// COALESCE on installed_by_user_id: webhook-driven upserts pass NULL and
	// must preserve the audit info recorded by the install callback (plan 02).
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_installations
		    (provider, installation_rid, account_rid, account_login, account_type, status, installed_by_user_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		 ON CONFLICT (provider, installation_rid) DO UPDATE SET
		    account_rid          = EXCLUDED.account_rid,
		    account_login        = EXCLUDED.account_login,
		    account_type         = EXCLUDED.account_type,
		    status               = EXCLUDED.status,
		    installed_by_user_id = COALESCE(EXCLUDED.installed_by_user_id, vcs_installations.installed_by_user_id),
		    updated_at           = now()
		 RETURNING id`,
		string(inst.Provider), inst.InstallationRID,
		inst.AccountRID, inst.AccountLogin, string(inst.AccountType),
		string(inst.Status), installedBy,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert vcs installation: %w", err)
	}
	return id, nil
}
