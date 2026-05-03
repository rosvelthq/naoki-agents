package cloudwatch_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"naokiagents/service/adapters/logging/cloudwatch"
	domainlog "naokiagents/service/core/domain/log"
)

type fakeCW struct {
	mu     sync.Mutex
	events []types.InputLogEvent
}

func (f *fakeCW) PutLogEvents(_ context.Context, in *cloudwatchlogs.PutLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.PutLogEventsOutput, error) {
	f.mu.Lock()
	f.events = append(f.events, in.LogEvents...)
	f.mu.Unlock()
	return &cloudwatchlogs.PutLogEventsOutput{}, nil
}

func TestAdapter_SendsOnFlush(t *testing.T) {
	fake := &fakeCW{}
	a := cloudwatch.New(fake, "test-group", "test-stream")
	defer a.Close()

	a.Log(domainlog.NewInfo("hello", domainlog.Field("job_id", "j1")))
	a.Log(domainlog.NewWarn("oops", domainlog.Field("reason", "gate")))

	// Close flushes the queue.
	a.Close()

	fake.mu.Lock()
	n := len(fake.events)
	fake.mu.Unlock()

	if n < 2 {
		t.Errorf("expected >=2 events, got %d", n)
	}
}

func TestAdapter_With_InheritsAttrs(t *testing.T) {
	fake := &fakeCW{}
	a := cloudwatch.New(fake, "g", "s")

	child := a.With(domainlog.Field("job_id", "j2"))
	child.Log(domainlog.NewInfo("child msg"))

	time.Sleep(1200 * time.Millisecond) // wait for flush

	fake.mu.Lock()
	events := fake.events
	fake.mu.Unlock()

	found := false
	for _, ev := range events {
		if ev.Message != nil && containsStr(*ev.Message, "j2") {
			found = true
		}
	}
	if !found {
		t.Errorf("inherited attr missing from events: %v", events)
	}
	a.Close()
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsStrHelper(s, sub))
}

func containsStrHelper(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
