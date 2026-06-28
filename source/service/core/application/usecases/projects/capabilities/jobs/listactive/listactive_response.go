package listactive

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

// JobView is one in-flight project job, projected to the fields the UI needs
// to render a "still running" indicator after a reload.
type JobView struct {
	ID        string
	Kind      string
	Status    string
	CreatedAt time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Jobs []JobView
}
