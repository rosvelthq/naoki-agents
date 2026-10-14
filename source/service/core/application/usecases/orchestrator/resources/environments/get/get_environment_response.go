package get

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
	Phase     string
	URL       string
	Endpoints []envshared.EndpointView
	LastError string
	ExpiresAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}
