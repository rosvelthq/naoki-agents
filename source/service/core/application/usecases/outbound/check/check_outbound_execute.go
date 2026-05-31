package check

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if cmd.Scope.Kind == "" || cmd.Scope.Value == "" {
		resp.Status = job.LogStatusUnworkable
		resp.Note = "missing scope kind or value"
		return resp, nil
	}

	pl, ok := u.planners[cmd.Scope.Kind]
	if !ok {
		resp.Status = job.LogStatusUnworkable
		resp.Note = fmt.Sprintf("unsupported scope kind %q", cmd.Scope.Kind)
		return resp, nil
	}

	plan, err := pl.Plan(ctx, cmd.Scope)
	if err != nil {
		return resp, fmt.Errorf("outboundcheck: plan %s/%s: %w", cmd.Scope.Kind, cmd.Scope.Value, err)
	}
	if plan.Stale {
		resp.Status = job.LogStatusSucceeded
		resp.Note = fmt.Sprintf("stale: %s/%s", cmd.Scope.Kind, cmd.Scope.Value)
		return resp, nil
	}

	if err := u.notifier.Execute(ctx, cmd.Scope, plan.Template, plan.Payload); err != nil {
		return resp, fmt.Errorf("outboundcheck: execute %s/%s: %w", cmd.Scope.Kind, cmd.Scope.Value, err)
	}

	resp.Status = job.LogStatusSucceeded
	resp.Note = fmt.Sprintf("notified %s/%s template=%s", cmd.Scope.Kind, cmd.Scope.Value, plan.Template)
	return resp, nil
}
