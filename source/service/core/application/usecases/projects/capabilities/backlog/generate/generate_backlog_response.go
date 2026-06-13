package generate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/backlog"
)

// Response holds the generated backlog.
type Response struct {
	interfaces.UseCaseBaseResponse
	Backlog backlog.Backlog
}
