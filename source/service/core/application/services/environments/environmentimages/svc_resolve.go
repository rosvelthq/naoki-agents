package environmentimages

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// Resolve refreshes the persisted manifest digest from the fingerprint tag.
// The full reference is for provisioning; the build row keeps the bare digest.
func (s *service) Resolve(ctx context.Context, build repoimagebuild.Build) (string, bool, error) {
	ref, found, err := s.builder.Resolve(ctx, build.Fingerprint)
	if err != nil {
		return "", false, fmt.Errorf("resolve image: %w", err)
	}
	if !found {
		return "", false, nil
	}
	digest := environments.ImageDigest(ref)
	if !strings.HasPrefix(digest, "sha256:") {
		return "", false, fmt.Errorf("resolve image: missing manifest digest: %w", output.ErrInfrastructure)
	}
	if digest != build.Digest {
		if err := s.builds.MarkSucceeded(ctx, build.ID, digest); err != nil {
			return "", false, fmt.Errorf("refresh image digest: %w", err)
		}
	}
	return ref, true, nil
}
