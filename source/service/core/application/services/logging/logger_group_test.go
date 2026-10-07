package logging

import (
	"fmt"
	"sync"
	"testing"

	"naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// captureLogger records every entry it receives, after applying its own
// modifiers, the way the real sink adapters do.
type captureLogger struct {
	mods    []func(log.Unknown) log.Unknown
	mu      *sync.Mutex
	entries *[]log.Entry
}

func newCaptureLogger() *captureLogger {
	return &captureLogger{mu: &sync.Mutex{}, entries: &[]log.Entry{}}
}

func (c *captureLogger) With(mod func(log.Unknown) log.Unknown) output.Logger {
	child := &captureLogger{mu: c.mu, entries: c.entries}
	child.mods = append(append([]func(log.Unknown) log.Unknown{}, c.mods...), mod)
	return child
}

func (c *captureLogger) Log(wl log.Writable) {
	e := log.Snapshot(log.Apply(wl, c.mods))
	c.mu.Lock()
	*c.entries = append(*c.entries, e)
	c.mu.Unlock()
}

func (c *captureLogger) byMessage() map[string]map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]map[string]any, len(*c.entries))
	for i := range *c.entries {
		e := (*c.entries)[i]
		out[e.Message()] = e.Context()["fields"]
	}
	return out
}

// TestWithDoesNotMutateParent reproduces the production leak: a handler logging
// through the root group carried job_id/worker fields that a worker pool had
// attached via root.With(...) for an unrelated job.
func TestWithDoesNotMutateParent(t *testing.T) {
	t.Parallel()
	sink := newCaptureLogger()
	g := BuildLoggersGroup(sink)
	var root output.Logger = &g

	jobLogger := root.With(log.Fields("worker", "naoki-worker-NAOKIFILE_EVALUATION-0", "job_id", "job-A"))
	jobLogger.Log(log.NewInfo("job claimed"))
	root.Log(log.NewInfo("v2 thread request", log.Fields("route", "GET /threads")))

	got := sink.byMessage()
	if _, leaked := got["v2 thread request"]["job_id"]; leaked {
		t.Fatalf("root logger carries job_id from a derived logger: %v", got["v2 thread request"])
	}
	if got["job claimed"]["job_id"] != "job-A" {
		t.Fatalf("job logger lost its job_id: %v", got["job claimed"])
	}
}

// TestConcurrentWithIsolatesFields mirrors two worker goroutines deriving job
// loggers from the shared root while an HTTP handler logs through the root.
// Run with -race: before the fix With appended to the shared root's modifier
// slice, a data race, and every job logger aliased the same root.
func TestConcurrentWithIsolatesFields(t *testing.T) {
	t.Parallel()
	sink := newCaptureLogger()
	g := BuildLoggersGroup(sink)
	var root output.Logger = &g

	const workers = 16
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(2)
		go func() {
			defer wg.Done()
			jobID := fmt.Sprintf("job-%d", i)
			l := root.With(log.Fields("job_id", jobID, "repository_id", "repo-"+jobID))
			l.Log(log.NewInfo("job claimed " + jobID))
		}()
		go func() {
			defer wg.Done()
			root.Log(log.NewInfo(fmt.Sprintf("v2 thread request %d", i), log.Fields("route", "r")))
		}()
	}
	wg.Wait()

	got := sink.byMessage()
	for i := range workers {
		jobID := fmt.Sprintf("job-%d", i)
		fields := got["job claimed "+jobID]
		if fields["job_id"] != jobID || fields["repository_id"] != "repo-"+jobID {
			t.Errorf("job %s logged foreign fields: %v", jobID, fields)
		}
		req := got[fmt.Sprintf("v2 thread request %d", i)]
		if _, leaked := req["job_id"]; leaked {
			t.Errorf("request %d carries job fields: %v", i, req)
		}
	}
}

// TestFanOutSinksDoNotSeeEachOthersFields: the group hands the same Writable to
// every sink; one sink's modifiers must not bleed into the next sink's entry.
func TestFanOutSinksDoNotSeeEachOthersFields(t *testing.T) {
	t.Parallel()
	first := newCaptureLogger()
	second := newCaptureLogger()
	g := BuildLoggersGroup(first.With(log.Field("sink", "first")), second)

	g.Log(log.NewInfo("hello"))

	if v, leaked := second.byMessage()["hello"]["sink"]; leaked {
		t.Fatalf("second sink saw first sink's field sink=%v", v)
	}
}
