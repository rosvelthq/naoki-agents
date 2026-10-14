package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
)

type EnvironmentItem struct {
	ID        string
	TicketID  string
	ProjectID string
	Status    string
	AppStatus string
	AppError  string
	Phase     string
	URL       string
	Endpoints []envshared.EndpointView
	ExpiresAt *time.Time
	CreatedAt time.Time
	LastError string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []EnvironmentItem
	Total int
}
