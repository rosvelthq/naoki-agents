package listinstallationrepositories

import "naokiagents/service/core/application/interfaces"

// Command lists the repos the caller can see under a specific installation.
// UserID is the Naoki account id (used to look up the OAuth token).
// ExternalInstallationID is the provider-native installation id (plan 07
// step 3). The result is re-queried from GitHub per request; the cache in
// plan 03 is never used as an authorisation source.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID                 string
	ExternalInstallationID string
}
