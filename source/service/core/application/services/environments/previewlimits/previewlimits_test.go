package previewlimits

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

type fakeEntitlements struct {
	snap interfaces.EntitlementsSnapshot
}

func (f fakeEntitlements) Check(context.Context, interfaces.EntitlementCheck) error { return nil }
func (f fakeEntitlements) Snapshot(context.Context, string) (interfaces.EntitlementsSnapshot, error) {
	return f.snap, nil
}
func (f fakeEntitlements) CheckWithinQuota(context.Context, string) error { return nil }

type fakeUsage struct {
	usage     output.EnvironmentUsage
	excluded  string
	overSince *time.Time
	running   []output.RunningEnvironment
}

func (f *fakeUsage) PreviewUsage(_ context.Context, _, exclude string, _, _ time.Time) (output.EnvironmentUsage, error) {
	f.excluded = exclude
	return f.usage, nil
}
func (f *fakeUsage) PreviewGrace(context.Context, string) (*time.Time, error) {
	return f.overSince, nil
}
func (f *fakeUsage) SetPreviewGrace(_ context.Context, _ string, t time.Time) error {
	if f.overSince == nil {
		f.overSince = &t
	}
	return nil
}
func (f *fakeUsage) ClearPreviewGrace(context.Context, string) error { f.overSince = nil; return nil }
func (f *fakeUsage) ListRunningEnvironments(context.Context, string) ([]output.RunningEnvironment, error) {
	return f.running, nil
}
func (f *fakeUsage) ListOrganizationsWithRunningEnvironments(context.Context) ([]string, error) {
	return []string{"org-1"}, nil
}

type recorder struct {
	stopped  []string
	notified []string
}

// freePlan is 2 vCPU / 4096 MiB concurrent and 40 vCPU-hours a month.
func freePlan() interfaces.EntitlementsSnapshot {
	limited := func(v int64) interfaces.EntitlementValue {
		l, _ := billing.Limited(v)
		return interfaces.EntitlementValue{Limit: l}
	}
	return interfaces.EntitlementsSnapshot{
		Package: billing.Package{Code: billing.DefaultPlanCode},
		Values: map[billing.Feature]interfaces.EntitlementValue{
			billing.FeaturePreviewConcurrentVCPU:      limited(2),
			billing.FeaturePreviewConcurrentMemoryMiB: limited(4096),
			billing.FeaturePreviewVCPUHoursMonth:      limited(40),
		},
	}
}

func newService(t *testing.T, enabled bool, killSwitch string, usage *fakeUsage, now time.Time) (*Service, *recorder) {
	t.Helper()
	rec := &recorder{}
	svc := NewService(enabled, killSwitch, fakeEntitlements{snap: freePlan()}, usage,
		func(_ context.Context, _, id string) error { rec.stopped = append(rec.stopped, id); return nil },
		func(_ context.Context, _, ticketID, _ string) error {
			rec.notified = append(rec.notified, ticketID)
			return nil
		},
		nil)
	svc.now = func() time.Time { return now }
	return svc, rec
}

func TestCheckBoot_ConcurrentCPUBlocksAndExcludesTheBootingEnvironment(t *testing.T) {
	usage := &fakeUsage{usage: output.EnvironmentUsage{ConcurrentCPUMillis: 1500, ConcurrentMemoryMiB: 1024}}
	svc, _ := newService(t, true, "", usage, time.Now())
	err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024)
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) || reached.Feature != billing.FeaturePreviewConcurrentVCPU {
		t.Fatalf("err=%v", err)
	}
	if usage.excluded != "env-1" {
		t.Fatalf("excluded=%q", usage.excluded)
	}
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 500, 1024); err != nil {
		t.Fatalf("exactly at the cap must boot: %v", err)
	}
}

func TestCheckBoot_MemoryAndMonthlyCaps(t *testing.T) {
	svc, _ := newService(t, true, "", &fakeUsage{usage: output.EnvironmentUsage{ConcurrentMemoryMiB: 3584}}, time.Now())
	var reached *billing.ErrLimitReached
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024); !errors.As(err, &reached) || reached.Feature != billing.FeaturePreviewConcurrentMemoryMiB {
		t.Fatalf("memory: err=%v", err)
	}
	svc, _ = newService(t, true, "", &fakeUsage{usage: output.EnvironmentUsage{VCPUSeconds: 40 * 3600}}, time.Now())
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024); !errors.As(err, &reached) || reached.Feature != billing.FeaturePreviewVCPUHoursMonth {
		t.Fatalf("monthly: err=%v", err)
	}
}

func TestCheckBoot_BillingDisabledHasNoCapsButKillSwitchStillApplies(t *testing.T) {
	over := &fakeUsage{usage: output.EnvironmentUsage{ConcurrentCPUMillis: 99_000, VCPUSeconds: 1e9}}
	svc, _ := newService(t, false, "", over, time.Now())
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024); err != nil {
		t.Fatalf("disabled: %v", err)
	}
	svc, _ = newService(t, false, "all", over, time.Now())
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024); !errors.Is(err, domainenvironment.ErrBootDisabled) {
		t.Fatalf("kill switch all: %v", err)
	}
	svc, _ = newService(t, true, "free", &fakeUsage{}, time.Now())
	if err := svc.CheckBoot(context.Background(), "org-1", "env-1", 1000, 1024); !errors.Is(err, domainenvironment.ErrBootDisabled) {
		t.Fatalf("kill switch free: %v", err)
	}
}

func TestSweep_WarnsThenStopsAfterGraceAndClearsWhenUnder(t *testing.T) {
	start := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	usage := &fakeUsage{
		usage:   output.EnvironmentUsage{VCPUSeconds: 41 * 3600},
		running: []output.RunningEnvironment{{ID: "env-1", TicketID: "t-1"}, {ID: "env-2", TicketID: "t-1"}},
	}
	svc, rec := newService(t, true, "", usage, start)

	if err := svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if usage.overSince == nil || !usage.overSince.Equal(start) || len(rec.notified) != 1 || len(rec.stopped) != 0 {
		t.Fatalf("first sweep: over_since=%v notified=%v stopped=%v", usage.overSince, rec.notified, rec.stopped)
	}

	svc.now = func() time.Time { return start.Add(59 * time.Minute) }
	if err := svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rec.stopped) != 0 || len(rec.notified) != 1 {
		t.Fatalf("inside grace: notified=%v stopped=%v", rec.notified, rec.stopped)
	}

	svc.now = func() time.Time { return start.Add(time.Hour) }
	if err := svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rec.stopped) != 2 {
		t.Fatalf("after grace: stopped=%v", rec.stopped)
	}

	usage.usage.VCPUSeconds = 10 * 3600
	if err := svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if usage.overSince != nil {
		t.Fatalf("under the cap must clear the grace, over_since=%v", usage.overSince)
	}
}

func TestPeriod_UsesSubscriptionOrCalendarMonth(t *testing.T) {
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	start, end := Period(now, billing.Subscription{})
	if !start.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) || !end.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("calendar month: %v..%v", start, end)
	}
	ps, pe := now.AddDate(0, 0, -3), now.AddDate(0, 0, 27)
	if start, end = Period(now, billing.Subscription{CurrentPeriodStart: &ps, CurrentPeriodEnd: &pe}); !start.Equal(ps) || !end.Equal(pe) {
		t.Fatalf("subscription: %v..%v", start, end)
	}
	stale := now.AddDate(0, 0, -1)
	if start, _ = Period(now, billing.Subscription{CurrentPeriodStart: &ps, CurrentPeriodEnd: &stale}); !start.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("a stale period falls back to the calendar month: %v", start)
	}
}
