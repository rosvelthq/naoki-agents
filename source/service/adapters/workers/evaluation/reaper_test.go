package evaluation

import (
	"context"
	"testing"
	"time"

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

func (f *fakeProvider) PruneOrphanJobNetworks(context.Context) error {
	f.pruned = true
	return nil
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

	r := NewReaper(p, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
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
	r := NewReaper(p, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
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
	r := NewReaper(p, ReaperConfig{ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }
	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.removed) != 1 || p.removed[0] != "c-exec" {
		t.Errorf("expected execution container reaped, got removed=%v", p.removed)
	}
}

func TestReaper_RunStopsOnContextCancel(t *testing.T) {
	p := &fakeProvider{}
	r := NewReaper(p, ReaperConfig{Interval: time.Hour}, nil)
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
