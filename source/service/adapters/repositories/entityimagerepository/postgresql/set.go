package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/image"
)

func (r *Repository) Set(ctx context.Context, kind image.OwnerKind, ownerID, imageID string) (string, error) {
	img := toNull(imageID)
	switch kind {
	case image.OwnerOrgLogo:
		// The org logo's entity is the current org itself; org_organizations
		// is keyed by id, which equals the organization scope.
		return r.setPointer(ctx,
			`WITH prev AS (SELECT logo_image_id AS old FROM org_organizations WHERE id = $1)
			 UPDATE org_organizations o SET logo_image_id = $2, updated_at = now()
			 FROM prev WHERE o.id = $1
			 RETURNING prev.old`,
			r.org.ID(), img)
	case image.OwnerUserAvatar:
		return r.setPointer(ctx,
			`WITH prev AS (SELECT avatar_image_id AS old FROM org_members WHERE organization_id = $1 AND account_id = $2)
			 UPDATE org_members m SET avatar_image_id = $3
			 FROM prev WHERE m.organization_id = $1 AND m.account_id = $2
			 RETURNING prev.old`,
			r.org.ID(), ownerID, img)
	case image.OwnerAgentImage:
		return r.setPointer(ctx,
			`WITH prev AS (SELECT image_id AS old FROM org_agents WHERE organization_id = $1 AND id = $2)
			 UPDATE org_agents a SET image_id = $3, updated_at = now()
			 FROM prev WHERE a.organization_id = $1 AND a.id = $2
			 RETURNING prev.old`,
			r.org.ID(), ownerID, img)
	default:
		return "", fmt.Errorf("entityimagerepository: kind %q has no image pointer", kind)
	}
}

func (r *Repository) setPointer(ctx context.Context, query string, args ...any) (string, error) {
	var old sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx, query, args...).Scan(&old)
	// No matching entity row in this org → nothing to point; treat as a
	// no-op so a stray owner id can't crash the caller.
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("set entity image pointer: %w", err)
	}
	return old.String, nil
}
