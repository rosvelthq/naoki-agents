package dependencyanalyzer

import (
	"context"

	"naokiagents/service/core/application/library/tracing"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

func (s *service) logger(ctx context.Context) output.Logger {
	base := s.log
	if base == nil {
		base = output.Discard
	}
	return tracing.LoggerFromContext(ctx, base)
}

func (s *service) logWarn(ctx context.Context, msg string, kv ...any) {
	s.logger(ctx).Log(domainlog.NewWarn(msg, domainlog.Fields(kv...)))
}

func (s *service) logInfo(ctx context.Context, msg string, kv ...any) {
	s.logger(ctx).Log(domainlog.NewInfo(msg, domainlog.Fields(kv...)))
}

func (s *service) logLogOnlyBlockers(ctx context.Context, ticketID string, blockers []DetectedBlocker) {
	for _, b := range blockers {
		if ClassifyConfidence(b.Confidence) != ActionLogOnly {
			continue
		}
		s.logInfo(ctx, "dependencyanalyzer: low confidence dependency",
			"ticket_id", ticketID,
			"peer_ticket_id", b.BlockerTicketID,
			"confidence", b.Confidence,
			"rule_kind", string(b.Kind),
			"reason", b.Reason,
		)
	}
}
