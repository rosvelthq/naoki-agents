package log

import (
	"fmt"
	"sync"
	"testing"
)

func TestPutContextDoesNotMutateReceiver(t *testing.T) {
	t.Parallel()
	base := NewInfo("base", Fields("route", "r"))

	derived := Apply(base, []func(Unknown) Unknown{Fields("job_id", "job-A")})

	if _, leaked := Unwrap(base).Context["fields"]["job_id"]; leaked {
		t.Fatalf("base writable mutated through Apply: %v", Unwrap(base).Context)
	}
	if got := Unwrap(derived).Context["fields"]; got["job_id"] != "job-A" || got["route"] != "r" {
		t.Fatalf("derived fields = %v, want route and job_id", got)
	}
}

func TestSetContextDoesNotMutateReceiver(t *testing.T) {
	t.Parallel()
	base := New("base")

	_ = base.SetContext("labels", map[string]any{"phase": "build_image"})

	if _, leaked := base.Context["labels"]; leaked {
		t.Fatalf("base mutated through SetContext: %v", base.Context)
	}
}

// TestConcurrentApplyOnSharedWritable: one Writable fanned out to several
// loggers in parallel. Before copy-on-write this was a concurrent map write
// (race detector failure, or a runtime crash) and fields crossed over.
func TestConcurrentApplyOnSharedWritable(t *testing.T) {
	t.Parallel()
	shared := NewInfo("shared", Fields("route", "r"))

	const n = 32
	results := make([]Entry, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mods := []func(Unknown) Unknown{
				Fields("job_id", fmt.Sprintf("job-%d", i)),
				Label("pipeline_phase", fmt.Sprintf("phase-%d", i)),
			}
			results[i] = Snapshot(Apply(shared, mods))
		}()
	}
	wg.Wait()

	for i, e := range results {
		ctx := e.Context()
		if ctx["fields"]["job_id"] != fmt.Sprintf("job-%d", i) {
			t.Errorf("entry %d job_id = %v", i, ctx["fields"]["job_id"])
		}
		if ctx["labels"]["pipeline_phase"] != fmt.Sprintf("phase-%d", i) {
			t.Errorf("entry %d pipeline_phase = %v", i, ctx["labels"]["pipeline_phase"])
		}
	}
	if got := Unwrap(shared).Context; len(got["fields"]) != 1 || got["labels"] != nil {
		t.Errorf("shared writable mutated: %v", got)
	}
}
