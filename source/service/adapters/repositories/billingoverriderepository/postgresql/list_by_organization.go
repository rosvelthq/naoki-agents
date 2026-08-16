package postgresql

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (r *Repository) ListByOrganization(ctx context.Context, organizationID string) (map[billing.Feature]billing.Limit, error) {
	if organizationID == "" {
		return nil, fmt.Errorf("organization_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT key, value FROM bil_entitlement_overrides WHERE organization_id = $1`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("list bil_entitlement_overrides: %w", err)
	}
	defer rows.Close()
	out := map[billing.Feature]billing.Limit{}
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("scan bil_entitlement_overrides: %w", err)
		}
		feature := billing.Feature(key)
		if !feature.IsValid() {
			return nil, fmt.Errorf("invalid override key %q", key)
		}
		var limit billing.Limit
		if err := json.Unmarshal(raw, &limit); err != nil {
			return nil, fmt.Errorf("unmarshal override %s: %w", key, err)
		}
		out[feature] = limit
	}
	return out, rows.Err()
}
