package output

import (
	"context"

	"naokiagents/service/core/domain/outbound"
)

// OutboundNotifier requests human communication for a scope.
// Multiple adapters implement this port; the notifier service composes them.
type OutboundNotifier interface {
	Execute(ctx context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error
}
