package get

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID             string
	OrganizationID string
	Title          *string
	CreatedBy      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ArchivedAt     *time.Time
}
