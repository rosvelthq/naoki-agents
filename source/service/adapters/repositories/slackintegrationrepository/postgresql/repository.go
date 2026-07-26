package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/slack"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.SlackIntegrationRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// Upsert inserts or refreshes the integration keyed by organization_id. The
// webhook URL is always overwritten by the fresh exchange (a re-connect swaps
// the channel/webhook wholesale).
func (r *Repository) Upsert(ctx context.Context, integration slack.Integration) (string, error) {
	if integration.OrganizationID == "" || integration.WebhookURL == "" || integration.TeamID == "" {
		return "", fmt.Errorf("%w: organization_id, team_id and webhook_url are required", slack.ErrInvalidIntegration)
	}
	var configuredBy sql.NullString
	if integration.ConfiguredBy != "" {
		configuredBy = sql.NullString{String: integration.ConfiguredBy, Valid: true}
	}

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO slack_integrations
		    (organization_id, team_id, team_name, channel_id, channel_name, webhook_url, configured_by, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		 ON CONFLICT (organization_id) DO UPDATE SET
		    team_id       = EXCLUDED.team_id,
		    team_name     = EXCLUDED.team_name,
		    channel_id    = EXCLUDED.channel_id,
		    channel_name  = EXCLUDED.channel_name,
		    webhook_url   = EXCLUDED.webhook_url,
		    configured_by = EXCLUDED.configured_by,
		    updated_at    = now()
		 RETURNING id`,
		integration.OrganizationID, integration.TeamID, integration.TeamName,
		integration.ChannelID, integration.ChannelName, integration.WebhookURL, configuredBy,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert slack integration: %w", err)
	}
	return id, nil
}

func (r *Repository) GetByOrganization(ctx context.Context, organizationID string) (*slack.Integration, error) {
	if organizationID == "" {
		return nil, fmt.Errorf("%w: organization_id is required", slack.ErrInvalidIntegration)
	}
	var (
		integration  slack.Integration
		configuredBy sql.NullString
		createdAt    time.Time
		updatedAt    time.Time
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, team_id, team_name, channel_id, channel_name, webhook_url, configured_by, created_at, updated_at
		 FROM slack_integrations WHERE organization_id = $1`,
		organizationID,
	).Scan(
		&integration.ID, &integration.OrganizationID, &integration.TeamID, &integration.TeamName,
		&integration.ChannelID, &integration.ChannelName, &integration.WebhookURL, &configuredBy,
		&createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get slack integration: %w", err)
	}
	if configuredBy.Valid {
		integration.ConfiguredBy = configuredBy.String
	}
	integration.CreatedAt = createdAt
	integration.UpdatedAt = updatedAt
	return &integration, nil
}

func (r *Repository) DeleteByOrganization(ctx context.Context, organizationID string) error {
	if organizationID == "" {
		return fmt.Errorf("%w: organization_id is required", slack.ErrInvalidIntegration)
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM slack_integrations WHERE organization_id = $1`, organizationID,
	)
	if err != nil {
		return fmt.Errorf("delete slack integration: %w", err)
	}
	return nil
}
