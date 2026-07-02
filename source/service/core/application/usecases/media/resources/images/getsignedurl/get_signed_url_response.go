package getsignedurl

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	URL       string
	ExpiresAt time.Time
}
