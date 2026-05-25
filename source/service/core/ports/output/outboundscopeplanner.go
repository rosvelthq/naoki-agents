package output

import (
	"context"

	"naokiagents/service/core/domain/outbound"
)

// OutboundPlan is the result of planning outbound at job claim time.
type OutboundPlan struct {
	Template outbound.Template
	Payload  outbound.Payload
	Stale    bool
}

// OutboundScopePlanner decides whether outbound still applies for a scope
// and builds template+payload. Implementations live per scope kind (e.g. ticket).
type OutboundScopePlanner interface {
	Plan(ctx context.Context, scope outbound.Scope) (OutboundPlan, error)
}
