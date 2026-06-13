package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type SecretItem struct {
	Name      string
	Reference string
	KeyID     string
	CreatedAt time.Time
	RotatedAt *time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Secrets []SecretItem
}
