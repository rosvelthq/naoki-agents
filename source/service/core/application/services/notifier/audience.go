package notifier

import (
	"context"

	"naokiagents/service/core/domain/outbound"
)

// AudienceResolver resolves human targets for a scope kind.
type AudienceResolver interface {
	Resolve(ctx context.Context, scope outbound.Scope) (outbound.Audience, error)
}

// AuditRecorder records outbound attempts for a scope kind.
type AuditRecorder interface {
	Record(ctx context.Context, scope outbound.Scope, template outbound.Template, channel string, status string, note string)
}
