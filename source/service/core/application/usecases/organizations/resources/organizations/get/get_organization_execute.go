package get

import (
	"context"
	"fmt"

	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	orgID := uc.currentOrg.ID()
	org, err := uc.orgs.GetByID(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrOrganizationNotFound)
	}
	return Response{Organization: *org, LogoSignedURL: uc.resolveLogoURL(ctx, orgID)}, nil
}

// resolveLogoURL embeds a short-lived signed URL to the org logo (D-27). It is
// best-effort: when storage is disabled, no logo is set, or the pointer/sign
// step fails, the URL is simply omitted rather than failing the detail read.
func (uc *UseCase) resolveLogoURL(ctx context.Context, orgID string) string {
	if uc.images == nil || uc.logo == nil {
		return ""
	}
	objectID, err := uc.logo.GetLogoObjectID(ctx, orgID)
	if err != nil || objectID == "" {
		return ""
	}
	url, err := uc.images.SignedURL(ctx, objectID)
	if err != nil {
		return ""
	}
	return url
}
