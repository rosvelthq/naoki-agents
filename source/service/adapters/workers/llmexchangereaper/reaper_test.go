package llmexchangereaper

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

var _ output.LLMExchangeSweeper = (*stubSweeper)(nil)

type stubSweeper struct {
	calls   int
	deleted int64
	err     error
}

func (s *stubSweeper) DeleteExpired(context.Context) (int64, error) {
	s.calls++
	return s.deleted, s.err
}

func TestRunSweepsOncePerTickAndReturnsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sweeper := &stubSweeper{}
	reaper := NewReaper(sweeper, Config{}, nil)
	ticks := 0
	reaper.tick = func(context.Context, time.Duration) bool {
		ticks++
		if ticks == 3 {
			cancel()
			return false
		}
		return true
	}

	reaper.Run(ctx)

	if sweeper.calls != 2 {
		t.Fatalf("DeleteExpired calls = %d, want 2", sweeper.calls)
	}
}

func TestRunContinuesAfterSweepError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sweeper := &stubSweeper{err: errors.New("delete failed")}
	reaper := NewReaper(sweeper, Config{}, nil)
	ticks := 0
	reaper.tick = func(context.Context, time.Duration) bool {
		ticks++
		if ticks == 3 {
			cancel()
			return false
		}
		return true
	}

	reaper.Run(ctx)

	if sweeper.calls != 2 {
		t.Fatalf("DeleteExpired calls = %d, want 2", sweeper.calls)
	}
}

func TestSweepOnceReturnsDeletedCount(t *testing.T) {
	sweeper := &stubSweeper{deleted: 3}
	reaper := NewReaper(sweeper, Config{}, nil)

	got, err := reaper.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != 3 {
		t.Fatalf("deleted = %d, want 3", got)
	}
	if sweeper.calls != 1 {
		t.Fatalf("DeleteExpired calls = %d, want 1", sweeper.calls)
	}
}

func TestConfigWithDefaults(t *testing.T) {
	if got := (Config{}).withDefaults().Interval; got != DefaultInterval {
		t.Fatalf("zero Interval = %s, want %s", got, DefaultInterval)
	}
	if got := (Config{Interval: -time.Second}).withDefaults().Interval; got != DefaultInterval {
		t.Fatalf("negative Interval = %s, want %s", got, DefaultInterval)
	}
}

func TestNewReaperPanicsWithoutSweeper(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewReaper did not panic")
		}
	}()

	NewReaper(nil, Config{}, nil)
}

func TestNewReaperAcceptsNilLogger(t *testing.T) {
	reaper := NewReaper(&stubSweeper{deleted: 1}, Config{}, nil)
	if _, err := reaper.SweepOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// The tick seam's return value is the stop signal on its own: the real
// sleepUntilTick reports false when the context is done, and Run must honour
// that without separately inspecting the context. A Run that only checked
// ctx.Err() would pass every test above — they cancel and stop in the same
// call — and then ignore any other reason the clock has to say stop.
func TestRunStopsWhenTickReportsStopWithALiveContext(t *testing.T) {
	sweeper := &stubSweeper{}
	reaper := NewReaper(sweeper, Config{}, nil)
	reaper.tick = func(context.Context, time.Duration) bool { return false }

	// Run is given a deadline rather than called inline: a Run that ignores the
	// stop signal does not fail here, it spins forever, and a hung package is a
	// far worse test failure than a reported one.
	done := make(chan struct{})
	go func() {
		reaper.Run(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after the clock said stop; it is ignoring the tick seam")
	}

	if sweeper.calls != 0 {
		t.Fatalf("DeleteExpired calls = %d, want 0: Run swept after the clock said stop", sweeper.calls)
	}
}

func TestSleepUntilTickReportsStopOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// An hour it must not wait: a cancelled context wins immediately.
	if sleepUntilTick(ctx, time.Hour) {
		t.Fatal("sleepUntilTick reported a tick on a cancelled context")
	}
}

func TestSleepUntilTickReportsATickAfterTheInterval(t *testing.T) {
	if !sleepUntilTick(context.Background(), time.Millisecond) {
		t.Fatal("sleepUntilTick did not report the elapsed interval")
	}
}
