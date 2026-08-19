package recalculate

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	MessageID string
	PricedAt  time.Time
	Reason    string
}
