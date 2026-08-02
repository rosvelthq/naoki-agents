package evaluation

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type fakeProvider struct {
	containers []output.ListedEnvironment
	removed    []string
	pruned     bool
}

func (f *fakeProvider) NewGroup() output.EnvironmentsGroup { panic("unused") }
func (f *fakeProvider) Close() error                       { return nil }

func (f *fakeProvider) List(_ context.Context, sel map[string]string) ([]output.ListedEnvironment, error) {
	var out []output.ListedEnvironment
	for _, c := range f.containers {
		ok := true
		for k, v := range sel {
			if c.Labels[k] != v {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeProvider) Remove(_ context.Context, id string) error {
	f.removed = append(f.removed, id)
	for i, c := range f.containers {
		if c.ID == id {
			f.containers = append(f.containers[:i], f.containers[i+1:]...)
			break
		}
	}
	return nil
}

func (*fakeProvider) ExecContainer(context.Context, string, []string, string) (output.ExecResult, error) {
	return output.ExecResult{}, nil
}

func (*fakeProvider) CopyPath(context.Context, string, string, string) error { return nil }

func (*fakeProvider) ContainerReachableAddr(context.Context, string, string, int) (string, error) {
	return "127.0.0.1:8080", nil
}

func (f *fakeProvider) PruneOrphanJobNetworks(context.Context) error {
	f.pruned = true
	return nil
}

type fakeJobQueue struct {
	status         map[string]job.Status
	lastActivityAt map[string]time.Time
	lookupErr      error
}

func (f *fakeJobQueue) GetByIDs(_ context.Context, jobIDs []string) (map[string]*job.Job, error) {
	if f.lookupErr != nil {
		return nil, f.lookupErr
	}
	out := make(map[string]*job.Job, len(jobIDs))
	for _, id := range jobIDs {
		j, _ := f.getByID(id)
		if j != nil {
			out[id] = j
		}
	}
	return out, nil
}

func (f *fakeJobQueue) getByID(jobID string) (*job.Job, error) {
	if f.status == nil {
		return nil, nil
	}
	st, ok := f.status[jobID]
	if !ok {
		return nil, nil
	}
	j := &job.Job{ID: jobID, Status: st}
	if f.lastActivityAt != nil {
		if t, ok := f.lastActivityAt[jobID]; ok {
			j.LastActivityAt = &t
		}
	}
	return j, nil
}

func TestReaper_RemovesOldContainers(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-old",
			Labels:    map[string]string{"naoki.phase": "evaluation", "naoki.job_id": "job-old"},
			CreatedAt: now.Add(-30 * time.Minute),
		},
		{
			ID:        "c-fresh",
			Labels:    map[string]string{"naoki.phase": "evaluation", "naoki.job_id": "job-fresh"},
			CreatedAt: now.Add(-1 * time.Minute),
		},
	}}
	jq := &fakeJobQueue{
		status: map[string]job.Status{
			"job-old":   job.StatusRunning,
			"job-fresh": job.StatusRunning,
		},
		lastActivityAt: map[string]time.Time{
			"job-old":   now.Add(-30 * time.Minute),
			"job-fresh": now.Add(-1 * time.Minute),
		},
	}

	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 1 || p.removed[0] != "c-old" {
		t.Errorf("expected c-old reaped, got removed=%v", p.removed)
	}
	if !p.pruned {
		t.Error("expected network prune")
	}
}

func TestReaper_LeavesFreshContainersAlone(t *testing.T) {
	now := time.Now()
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{ID: "c-fresh", Labels: map[string]string{"naoki.phase": "evaluation"}, CreatedAt: now},
	}}
	r := NewReaper(p, nil, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now.Add(time.Minute) }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 0 {
		t.Errorf("fresh container wrongly reaped: %v", p.removed)
	}
}

func TestReaper_ReapsOldExecutionPhase(t *testing.T) {
	now := time.Now()
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{ID: "c-exec", Labels: map[string]string{"naoki.phase": "execution"}, CreatedAt: now.Add(-time.Hour)},
	}}
	r := NewReaper(p, nil, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }
	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 1 || p.removed[0] != "c-exec" {
		t.Errorf("expected execution container reaped, got removed=%v", p.removed)
	}
}

func TestReaper_KeepsRunningJobWithRecentActivity(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-2 * time.Minute)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-active",
			Labels:    map[string]string{"naoki.phase": "execution", "naoki.job_id": "job-active"},
			CreatedAt: now.Add(-2 * time.Hour),
		},
	}}
	jq := &fakeJobQueue{
		status:         map[string]job.Status{"job-active": job.StatusRunning},
		lastActivityAt: map[string]time.Time{"job-active": recent},
	}
	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 0 {
		t.Errorf("active running job container wrongly reaped: %v", p.removed)
	}
}

func TestReaper_ReapsRunningJobWithStaleActivity(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-30 * time.Minute)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-stale",
			Labels:    map[string]string{"naoki.phase": "execution", "naoki.job_id": "job-stale"},
			CreatedAt: now.Add(-2 * time.Hour),
		},
	}}
	jq := &fakeJobQueue{
		status:         map[string]job.Status{"job-stale": job.StatusRunning},
		lastActivityAt: map[string]time.Time{"job-stale": stale},
	}
	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 1 || p.removed[0] != "c-stale" {
		t.Errorf("expected stale running job container reaped, got removed=%v", p.removed)
	}
}

func TestReaper_ReapsFinishedJobImmediately(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-leak",
			Labels:    map[string]string{"naoki.phase": "evaluation", "naoki.job_id": "job-done"},
			CreatedAt: now.Add(-1 * time.Minute),
		},
	}}
	jq := &fakeJobQueue{status: map[string]job.Status{"job-done": job.StatusFinished}}
	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 1 || p.removed[0] != "c-leak" {
		t.Errorf("expected finished-job leak reaped, got removed=%v", p.removed)
	}
}

func TestReaper_KeepsQueuedJobContainer(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-queued",
			Labels:    map[string]string{"naoki.phase": "execution", "naoki.job_id": "job-queued"},
			CreatedAt: now.Add(-2 * time.Hour),
		},
	}}
	jq := &fakeJobQueue{status: map[string]job.Status{"job-queued": job.StatusQueued}}
	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 0 {
		t.Errorf("queued job container wrongly reaped: %v", p.removed)
	}
}

func TestReaper_SkipsReapWhenJobLookupFails(t *testing.T) {
	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-2 * time.Hour)
	p := &fakeProvider{containers: []output.ListedEnvironment{
		{
			ID:        "c-stale",
			Labels:    map[string]string{"naoki.phase": "execution", "naoki.job_id": "job-stale"},
			CreatedAt: stale,
		},
	}}
	jq := &fakeJobQueue{
		status:    map[string]job.Status{"job-stale": job.StatusRunning},
		lookupErr: errors.New("db down"),
	}
	r := NewReaper(p, jq, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 0 {
		t.Errorf("expected no reap on lookup failure, got removed=%v", p.removed)
	}
}

func TestReaper_RunStopsOnContextCancel(t *testing.T) {
	p := &fakeProvider{}
	r := NewReaper(p, nil, ReaperConfig{Interval: time.Hour}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reaper did not stop on cancel")
	}
}
