// Package outboundcheck handles KindOutboundCheck jobs: plan per scope, then notifier.Execute.
package outboundcheck

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

// Handler runs outbound checks for any registered scope kind.
type Handler struct {
	notifier output.OutboundNotifier
	planners map[outbound.ScopeKind]output.OutboundScopePlanner
}

func New(notifier output.OutboundNotifier, planners map[outbound.ScopeKind]output.OutboundScopePlanner) *Handler {
	return &Handler{notifier: notifier, planners: planners}
}

func (h *Handler) Kind() job.Kind { return job.KindOutboundCheck }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalOutboundCheckPayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}
	if p.Scope.Kind == "" || p.Scope.Value == "" {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "missing scope kind or value",
		}, nil
	}

	pl, ok := h.planners[p.Scope.Kind]
	if !ok {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   fmt.Sprintf("unsupported scope kind %q", p.Scope.Kind),
		}, nil
	}

	plan, err := pl.Plan(ctx, p.Scope)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("outboundcheck: plan %s/%s: %w", p.Scope.Kind, p.Scope.Value, err)
	}
	if plan.Stale {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusSucceeded,
			Note:   fmt.Sprintf("stale: %s/%s", p.Scope.Kind, p.Scope.Value),
		}, nil
	}

	if err := h.notifier.Execute(ctx, p.Scope, plan.Template, plan.Payload); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("outboundcheck: execute %s/%s: %w", p.Scope.Kind, p.Scope.Value, err)
	}

	return interfaces.WorkerHandlerResult{
		Status: job.LogStatusSucceeded,
		Note:   fmt.Sprintf("notified %s/%s template=%s", p.Scope.Kind, p.Scope.Value, plan.Template),
	}, nil
}
