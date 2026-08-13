// Package supabasereconciler repairs branch-provisioning jobs that were lost
// between ticket persistence and queue dispatch.
package supabasereconciler

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	supabasebranchprovision "naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const defaultInterval = time.Minute

type Candidate struct {
	OrganizationID string
	AssignmentID   string
}

type ListCandidatesFn func(context.Context) ([]Candidate, error)
type RepairMissingFn func(context.Context) ([]Candidate, error)

type Reaper struct {
	list     ListCandidatesFn
	repair   RepairMissingFn
	dispatch interfaces.JobDispatchService
	logger   output.Logger
	interval time.Duration
}

func New(list ListCandidatesFn, repair RepairMissingFn, dispatch interfaces.JobDispatchService, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{list: list, repair: repair, dispatch: dispatch, logger: logger, interval: defaultInterval}
}

func (r *Reaper) Run(ctx context.Context) {
	// Sweep immediately so a restart repairs a lost event without waiting.
	r.sweep(ctx)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.sweep(ctx)
		}
	}
}

func (r *Reaper) sweep(ctx context.Context) {
	if r.list == nil || r.dispatch == nil {
		return
	}
	rows, err := r.list(ctx)
	if err != nil {
		r.logger.Log(domainlog.NewError("supabase assignment reconciliation failed", domainlog.Field("err", err)))
		return
	}
	if r.repair != nil {
		repaired, repairErr := r.repair(ctx)
		if repairErr != nil {
			r.logger.Log(domainlog.NewError("supabase missing assignment repair failed", domainlog.Field("err", repairErr)))
		} else {
			rows = append(rows, repaired...)
		}
	}
	for _, row := range rows {
		_, err := r.dispatch.Enqueue(ctx, supabasebranchprovision.JobRequest{
			JobConfiguration: jobenqueue.JobConfiguration{OrgID: row.OrganizationID},
			AssignmentID:     row.AssignmentID,
		})
		if err != nil {
			r.logger.Log(domainlog.NewWarn("supabase assignment enqueue repair failed",
				domainlog.Fields("assignment_id", row.AssignmentID, "err", err)))
		}
	}
}
