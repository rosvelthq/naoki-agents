package output

import "context"

// VCSProviderRegistry resolves authenticated VCSProvider instances.
// Each call may return a cached or freshly-authenticated provider
// depending on token expiry.
type VCSProviderRegistry interface {
	ForInstallation(ctx context.Context, installationID string) (VCSProvider, error)
}
