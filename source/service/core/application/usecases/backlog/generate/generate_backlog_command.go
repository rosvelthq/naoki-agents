package generate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/backlog"
)

// Command carries the inputs for backlog generation.
type Command struct {
	interfaces.UseCaseBaseCommand
	Name        string
	Description string
	ProductType backlog.ProductType // empty → "web" default
}
