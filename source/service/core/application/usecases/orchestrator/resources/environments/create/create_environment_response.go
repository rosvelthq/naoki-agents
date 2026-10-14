package create

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID        string
	TicketID  string
	ProjectID string
	Status    string
	AppStatus string
	AppError  string
	URL       string
	Endpoints []envshared.EndpointView
	ExpiresAt *time.Time
	CreatedAt time.Time
}
