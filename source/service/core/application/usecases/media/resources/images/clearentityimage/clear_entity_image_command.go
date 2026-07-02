package clearentityimage

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	Kind    string
	OwnerID string
}
