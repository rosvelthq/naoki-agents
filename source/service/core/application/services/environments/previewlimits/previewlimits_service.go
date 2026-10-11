// Package previewlimits caps preview environments by reserved CPU and memory
// (concurrent) and by vCPU-hours in the billing period (monthly).
package previewlimits

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	domainenvironment "naokiagents/service/core/domain/environment"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// Grace is how long previews keep running once an org is over its monthly cap.
const Grace = time.Hour

const (
	warningText = "This organization used its monthly preview compute. Running previews stop in 1 hour; upgrade the plan to keep them on."
	stoppedText = "Preview stopped: this organization used its monthly preview compute."
)

// Notify posts a notice to the ticket's conversation.
type Notify func(ctx context.Context, organizationID, ticketID, text string) error

// Stop requests the teardown of one environment.
type Stop func(ctx context.Context, organizationID, environmentID string) error

type Service struct {
	enabled      bool
	bootDisabled string
	entitlements interfaces.EntitlementsService
	usage        output.EnvironmentUsageRepository
	stop         Stop
	notify       Notify
	logger       output.Logger
	now          func() time.Time
}

var _ interfaces.PreviewLimitsService = (*Service)(nil)

// NewService returns a no-op when billing is disabled.
func NewService(enabled bool, bootDisabled string, entitlements interfaces.EntitlementsService, usage output.EnvironmentUsageRepository, stop Stop, notify Notify, logger output.Logger) *Service {
	if enabled && (entitlements == nil || usage == nil || stop == nil || notify == nil) {
		panic("previewlimits: entitlements, usage, stop and notify are required")
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Service{
		enabled: enabled, bootDisabled: strings.ToLower(strings.TrimSpace(bootDisabled)),
		entitlements: entitlements, usage: usage, stop: stop, notify: notify, logger: logger,
		now: func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) CheckBoot(ctx context.Context, organizationID, environmentID string, cpuMillis, memoryMiB int) error {
	if s.bootDisabled == "all" {
		return domainenvironment.ErrBootDisabled
	}
	if !s.enabled {
		return nil
	}
	snap, err := s.entitlements.Snapshot(ctx, organizationID)
	if err != nil {
		return err
	}
	if s.bootDisabled == "free" && snap.Package.Code == billing.DefaultPlanCode {
		return domainenvironment.ErrBootDisabled
	}
	u, err := s.usageFor(ctx, organizationID, environmentID, snap)
	if err != nil {
		return err
	}
	if err := check(billing.FeaturePreviewConcurrentVCPU, snap.Values, u.ConcurrentCPUMillis, int64(cpuMillis), 1000); err != nil {
		return err
	}
	if err := check(billing.FeaturePreviewConcurrentMemoryMiB, snap.Values, u.ConcurrentMemoryMiB, int64(memoryMiB), 1); err != nil {
		return err
	}
	return check(billing.FeaturePreviewVCPUHoursMonth, snap.Values, int64(u.VCPUSeconds), 0, 3600)
}

// check compares in base units (millicores, MiB, vCPU-seconds); the error
// reports plan units (vCPU, MiB, vCPU-hours).
func check(feature billing.Feature, values map[billing.Feature]interfaces.EntitlementValue, current, requested, scale int64) error {
	v, ok := values[feature]
	if !ok || v.Limit.Unlimited {
		return nil
	}
	limit := v.Limit.Value * scale
	if current+requested > limit || (requested == 0 && current >= limit) {
		return billing.LimitReached(feature, v.Limit.Value, current/scale)
	}
	return nil
}

func (s *Service) Usage(ctx context.Context, organizationID string) (interfaces.PreviewUsage, error) {
	if !s.enabled {
		return interfaces.PreviewUsage{}, nil
	}
	snap, err := s.entitlements.Snapshot(ctx, organizationID)
	if err != nil {
		return interfaces.PreviewUsage{}, err
	}
	return s.usageFor(ctx, organizationID, "", snap)
}

func (s *Service) usageFor(ctx context.Context, organizationID, excludeEnvironmentID string, snap interfaces.EntitlementsSnapshot) (interfaces.PreviewUsage, error) {
	start, end := Period(s.now(), snap.Subscription)
	u, err := s.usage.PreviewUsage(ctx, organizationID, excludeEnvironmentID, start, end)
	if err != nil {
		return interfaces.PreviewUsage{}, err
	}
	return interfaces.PreviewUsage{ConcurrentCPUMillis: u.ConcurrentCPUMillis, ConcurrentMemoryMiB: u.ConcurrentMemoryMiB, VCPUSeconds: u.VCPUSeconds}, nil
}

// Period is the subscription's current period, or the calendar month (UTC).
func Period(now time.Time, sub billing.Subscription) (time.Time, time.Time) {
	if sub.CurrentPeriodStart != nil && sub.CurrentPeriodEnd != nil && now.Before(*sub.CurrentPeriodEnd) {
		return *sub.CurrentPeriodStart, *sub.CurrentPeriodEnd
	}
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

func (s *Service) Sweep(ctx context.Context) error {
	if !s.enabled {
		return nil
	}
	orgs, err := s.usage.ListOrganizationsWithRunningEnvironments(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, orgID := range orgs {
		if err := s.sweepOrg(ctx, orgID); err != nil {
			errs = append(errs, fmt.Errorf("preview sweep %s: %w", orgID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) sweepOrg(ctx context.Context, orgID string) error {
	snap, err := s.entitlements.Snapshot(ctx, orgID)
	if err != nil {
		return err
	}
	monthly := snap.Values[billing.FeaturePreviewVCPUHoursMonth].Limit
	u, err := s.usageFor(ctx, orgID, "", snap)
	if err != nil {
		return err
	}
	if monthly.Unlimited || u.VCPUSeconds < float64(monthly.Value*3600) {
		return s.usage.ClearPreviewGrace(ctx, orgID)
	}
	running, err := s.usage.ListRunningEnvironments(ctx, orgID)
	if err != nil {
		return err
	}
	overSince, err := s.usage.PreviewGrace(ctx, orgID)
	if err != nil {
		return err
	}
	if overSince == nil {
		if err := s.usage.SetPreviewGrace(ctx, orgID, s.now()); err != nil {
			return err
		}
		s.notifyAll(ctx, orgID, running, warningText)
		return nil
	}
	if s.now().Sub(*overSince) < Grace {
		return nil
	}
	var errs []error
	for _, env := range running {
		if err := s.stop(ctx, orgID, env.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		s.notifyAll(ctx, orgID, []output.RunningEnvironment{env}, stoppedText)
	}
	return errors.Join(errs...)
}

// notifyAll is best effort: a missing notice never keeps a preview running.
func (s *Service) notifyAll(ctx context.Context, orgID string, envs []output.RunningEnvironment, text string) {
	seen := map[string]bool{}
	for _, env := range envs {
		if env.TicketID == "" || seen[env.TicketID] {
			continue
		}
		seen[env.TicketID] = true
		if err := s.notify(ctx, orgID, env.TicketID, text); err != nil {
			s.logger.Log(domainlog.NewWarn("preview limit notice failed",
				domainlog.Fields("organization_id", orgID, "ticket_id", env.TicketID, "err", err.Error())))
		}
	}
}
