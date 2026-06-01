package listuserinstallations

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

type Installation struct {
	ExternalID   string
	AccountID    int64
	AccountLogin string
	AccountType  vcs.AccountType
	Status       vcs.InstallationStatus
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Installations []Installation
}
