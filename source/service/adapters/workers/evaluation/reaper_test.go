package evaluation

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

type fakeRuntime struct {
	containers []output.ContainerInfo
	removed    []string
}

func (f *fakeRuntime) List(_ context.Context, sel map[string]string) ([]output.ContainerInfo, error) {
	var out []output.ContainerInfo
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
func (f *fakeRuntime) Remove(_ context.Context, id string) error {
	f.removed = append(f.removed, id)
	for i, c := range f.containers {
		if c.ID == id {
			f.containers = append(f.containers[:i], f.containers[i+1:]...)
			break
		}
	}
	return nil
}

// Unused port methods — panic to flag accidental coupling.
func (f *fakeRuntime) Create(context.Context, output.ContainerConfig) (string, error) {
	panic("unused")
}
func (f *fakeRuntime) Start(context.Context, string) error                        { panic("unused") }
func (f *fakeRuntime) Exec(context.Context, string, []string, string) (output.ExecResult, error) {
	panic("unused")
}
func (f *fakeRuntime) Stop(context.Context, string, time.Duration) error          { panic("unused") }
func (f *fakeRuntime) CopyTo(context.Context, string, string, string) error       { panic("unused") }
func (f *fakeRuntime) CopyFrom(context.Context, string, string, string) error     { panic("unused") }
func (f *fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	panic("unused")
}

func TestReaper_RemovesOldContainersAndDirs(t *testing.T) {
	dir := t.TempDir()
	leakedDir := filepath.Join(dir, "job-old")
	if err := os.MkdirAll(leakedDir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)
	rt := &fakeRuntime{containers: []output.ContainerInfo{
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

	r := NewReaper(rt, ReaperConfig{WorkspaceRoot: dir, ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rt.removed) != 1 || rt.removed[0] != "c-old" {
		t.Errorf("expected c-old reaped, got removed=%v", rt.removed)
	}
	if _, err := os.Stat(leakedDir); !os.IsNotExist(err) {
		t.Errorf("leaked workspace dir not cleaned: %v", err)
	}
}

func TestReaper_LeavesFreshContainersAlone(t *testing.T) {
	now := time.Now()
	rt := &fakeRuntime{containers: []output.ContainerInfo{
		{ID: "c-fresh", Labels: map[string]string{"naoki.phase": "evaluation"}, CreatedAt: now},
	}}
	r := NewReaper(rt, ReaperConfig{WorkspaceRoot: t.TempDir(), ReapAge: 10 * time.Minute}, nil)
	r.now = func() time.Time { return now.Add(time.Minute) }

	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rt.removed) != 0 {
		t.Errorf("fresh container wrongly reaped: %v", rt.removed)
	}
}

func TestReaper_IgnoresNonEvaluationPhase(t *testing.T) {
	now := time.Now()
	rt := &fakeRuntime{containers: []output.ContainerInfo{
		// Some other workload using the runtime.
		{ID: "c-other", Labels: map[string]string{"naoki.phase": "execution"}, CreatedAt: now.Add(-time.Hour)},
	}}
	r := NewReaper(rt, ReaperConfig{WorkspaceRoot: t.TempDir()}, nil)
	r.now = func() time.Time { return now }
	if err := r.sweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rt.removed) != 0 {
		t.Errorf("non-evaluation container must be ignored, got removed=%v", rt.removed)
	}
}

func TestReaper_RunStopsOnContextCancel(t *testing.T) {
	rt := &fakeRuntime{}
	r := NewReaper(rt, ReaperConfig{Interval: time.Hour}, nil)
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
