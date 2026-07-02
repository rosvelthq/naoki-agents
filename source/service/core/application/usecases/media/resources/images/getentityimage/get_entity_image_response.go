package getentityimage

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ImageID   string
	URL       string
	ExpiresAt time.Time
}
