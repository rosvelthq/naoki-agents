package previewinvite

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	Token        string
	AccountID    string
	AccountEmail string
}
