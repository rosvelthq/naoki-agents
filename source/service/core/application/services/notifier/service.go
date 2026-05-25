package notifier

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

// Channel is one OutboundNotifier implementation with a stable audit label.
type Channel struct {
	Label string
	Impl  output.OutboundNotifier
}

// Service is the composite OutboundNotifier: resolves audience once, fans out to channels.
// Best-effort across channels; errors.Join between them.
type Service struct {
	channels  []Channel
	audience  map[outbound.ScopeKind]AudienceResolver
	audit     map[outbound.ScopeKind]AuditRecorder
}

var _ output.OutboundNotifier = (*Service)(nil)

func NewService(
	channels []Channel,
	audience map[outbound.ScopeKind]AudienceResolver,
	audit map[outbound.ScopeKind]AuditRecorder,
) *Service {
	return &Service{
		channels:  channels,
		audience:  audience,
		audit:     audit,
	}
}

func (s *Service) Execute(ctx context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	return s.Outbound(ctx, scope, template, payload)
}

func (s *Service) Outbound(ctx context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	res, ok := s.audience[scope.Kind]
	if !ok {
		return fmt.Errorf("notifier: unsupported scope kind %q", scope.Kind)
	}
	aud, err := res.Resolve(ctx, scope)
	if err != nil {
		return fmt.Errorf("notifier: resolve audience: %w", err)
	}
	ctx = outbound.WithAudience(ctx, aud)

	var errs []error
	for _, ch := range s.channels {
		if err := ch.Impl.Execute(ctx, scope, template, payload); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ch.Label, err))
			s.recordAudit(ctx, scope, template, ch.Label, "failed", err.Error())
		} else {
			s.recordAudit(ctx, scope, template, ch.Label, "succeeded", "")
		}
	}
	return errors.Join(errs...)
}

func (s *Service) recordAudit(ctx context.Context, scope outbound.Scope, template outbound.Template, channel, status, note string) {
	if rec, ok := s.audit[scope.Kind]; ok {
		rec.Record(ctx, scope, template, channel, status, note)
	}
}
