package previewinvite

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	OrganizationName string
	Email            string
	ExpiresAt        time.Time
}
