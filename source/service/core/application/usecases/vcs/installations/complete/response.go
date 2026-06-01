package completeinstall

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

// Response describes the persisted installation. Returned to the HTTP handler
// so it can render a neutral success page; nothing tenant-scoped is exposed.
type Response struct {
	interfaces.UseCaseBaseResponse
	InstallationID string
	Provider       string
	ExternalID     string
	AccountLogin   string
	AccountType    vcs.AccountType
	Status         vcs.InstallationStatus
}
