package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/image"
)

func (r *Repository) Get(ctx context.Context, kind image.OwnerKind, ownerID string) (string, error) {
	switch kind {
	case image.OwnerOrgLogo:
		return r.getPointer(ctx,
			`SELECT logo_image_id FROM org_organizations WHERE id = $1`,
			r.org.ID())
	case image.OwnerUserAvatar:
		return r.getPointer(ctx,
			`SELECT avatar_image_id FROM org_members WHERE organization_id = $1 AND account_id = $2`,
			r.org.ID(), ownerID)
	case image.OwnerAgentImage:
		return r.getPointer(ctx,
			`SELECT image_id FROM org_agents WHERE organization_id = $1 AND id = $2`,
			r.org.ID(), ownerID)
	default:
		return "", fmt.Errorf("entityimagerepository: kind %q has no image pointer", kind)
	}
}

func (r *Repository) getPointer(ctx context.Context, query string, args ...any) (string, error) {
	var id sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get entity image pointer: %w", err)
	}
	return id.String, nil
}
