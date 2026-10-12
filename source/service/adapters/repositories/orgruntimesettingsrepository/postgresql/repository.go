package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/runtimesettings"
	"naokiagents/service/core/ports/output"
	pginfra "naokiagents/service/infrastructure/postgresql"
)

type Repository struct{ pg *pginfra.Client }

var _ output.OrgRuntimeSettingsRepository = (*Repository)(nil)

func NewRepository(pg *pginfra.Client) *Repository {
	if pg == nil || pg.DB == nil {
		panic("organization runtime settings: postgres client is required")
	}
	return &Repository{pg: pg}
}

func (r *Repository) Get(ctx context.Context, organizationID string) (runtimesettings.Settings, error) {
	var minutes sql.NullInt64
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT preview_ttl_minutes
		FROM org_runtime_settings WHERE organization_id = $1::uuid`, organizationID).Scan(&minutes)
	if err != nil {
		if err == sql.ErrNoRows {
			return runtimesettings.Settings{}, nil
		}
		return runtimesettings.Settings{}, fmt.Errorf("get organization runtime settings: %w", err)
	}
	settings := runtimesettings.Settings{}
	if minutes.Valid {
		value := int(minutes.Int64)
		settings.PreviewTTLMinutes = &value
	}
	return settings, nil
}

func (r *Repository) Upsert(ctx context.Context, organizationID string, settings runtimesettings.Settings) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `INSERT INTO org_runtime_settings
		(organization_id, preview_ttl_minutes) VALUES ($1::uuid, $2)
		ON CONFLICT (organization_id) DO UPDATE SET
			preview_ttl_minutes = EXCLUDED.preview_ttl_minutes,
			updated_at = now()`, organizationID, settings.PreviewTTLMinutes)
	if err != nil {
		return fmt.Errorf("upsert organization runtime settings: %w", err)
	}
	return nil
}
