package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

func verifyTestReceive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for verify runner")
		var zero T
		return zero
	}
}

func TestVerifyReportsLowestFailureAndCancelsLater(t *testing.T) {
	for _, lowerFails := range []bool{false, true} {
		t.Run(fmt.Sprint(lowerFails), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			started := make(chan int, 4)
			failMiddle, finishLower := make(chan struct{}), make(chan struct{})
			laterCanceled := make(chan struct{}, 1)
			result := make(chan error, 1)
			go func() {
				result <- runImageVerifySteps(ctx, []string{"lower", "middle", "later", "never"}, 3, func(ctx context.Context, _ string, index int) error {
					started <- index
					switch index {
					case 0:
						select {
						case <-finishLower:
						case <-ctx.Done():
							return fmt.Errorf("lower step canceled: %w", ctx.Err())
						}
						if lowerFails {
							return errors.New("lower failure")
						}
						return nil
					case 1:
						select {
						case <-failMiddle:
							return errors.New("middle failure")
						case <-ctx.Done():
							return ctx.Err()
						}
					default:
						<-ctx.Done()
						laterCanceled <- struct{}{}
						return ctx.Err()
					}
				})
			}()
			for range 3 {
				verifyTestReceive(t, started)
			}
			close(failMiddle)
			verifyTestReceive(t, laterCanceled)
			select {
			case err := <-result:
				t.Fatalf("returned before lower step finished: %v", err)
			default:
			}
			close(finishLower)
			err := verifyTestReceive(t, result)
			want := "verify step 1: middle failure"
			if lowerFails {
				want = "verify step 0: lower failure"
			}
			if err == nil || err.Error() != want {
				t.Fatalf("got %v, want %s", err, want)
			}
			if len(started) != 0 {
				t.Fatal("started a remaining step after failure")
			}
		})
	}
}

func TestVerifyBoundedConcurrency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started, release := make(chan int, 6), make(chan struct{})
	result := make(chan error, 1)
	var active, peak atomic.Int32
	go func() {
		result <- runImageVerifySteps(ctx, []string{"a", "b", "c", "d", "e", "f"}, 2, func(ctx context.Context, _ string, index int) error {
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			started <- index
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	verifyTestReceive(t, started)
	verifyTestReceive(t, started)
	for range 4 {
		release <- struct{}{}
		verifyTestReceive(t, started)
	}
	close(release)
	if err := verifyTestReceive(t, result); err != nil || peak.Load() != 2 {
		t.Fatalf("error=%v peak=%d, want 2", err, peak.Load())
	}
}

func TestVerifyParallelOneAndEmptySteps(t *testing.T) {
	t.Setenv("NAOKI_VERIFY_PARALLEL", "1")
	var indices []int
	var commands []string
	active := atomic.Int32{}
	err := runImageVerifySteps(context.Background(), []string{" ", " first ", "", "second", "third"}, verifyParallelFromEnv(), func(_ context.Context, step string, index int) error {
		if active.Add(1) != 1 {
			t.Error("overlapping steps with parallel=1")
		}
		defer active.Add(-1)
		indices = append(indices, index)
		commands = append(commands, step)
		return nil
	})
	if err != nil || !reflect.DeepEqual(indices, []int{1, 3, 4}) || !reflect.DeepEqual(commands, []string{"first", "second", "third"}) {
		t.Fatal(indices, commands, err)
	}
	if err := runImageVerifySteps(context.Background(), []string{"", "  "}, 4, func(context.Context, string, int) error {
		t.Fatal("ran an empty step")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCapacityRetry(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	s := limitsServer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	occupied, release := make(chan struct{}), make(chan struct{})
	rejected := make(chan struct{}, 1)
	result := make(chan error, 1)
	var attempts atomic.Int32
	go func() {
		result <- runImageVerifySteps(ctx, []string{"first", "second"}, 2, func(ctx context.Context, _ string, index int) error {
			if index == 1 {
				attempts.Add(1)
				select {
				case <-occupied:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			p := &project{}
			if err := s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "build", Memory: 1 << 20}}); err != nil {
				rejected <- struct{}{}
				return fmt.Errorf("reserve: %w", err)
			}
			defer s.releaseResources(p)
			if index == 0 {
				close(occupied)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		})
	}()
	verifyTestReceive(t, rejected)
	select {
	case err := <-result:
		t.Fatalf("capacity rejection failed verify before sibling released: %v", err)
	default:
	}
	close(release)
	if err := verifyTestReceive(t, result); err != nil || attempts.Load() != 2 {
		t.Fatalf("error=%v attempts=%d, want 2", err, attempts.Load())
	}
}

func TestVerifyCapacityWithoutSiblingFails(t *testing.T) {
	calls := 0
	err := runImageVerifySteps(context.Background(), []string{"step"}, 4, func(context.Context, string, int) error {
		calls++
		return &admissionError{"VM count"}
	})
	if calls != 1 || err == nil || err.Error() != "verify step 0: node capacity exhausted: VM count" {
		t.Fatal(calls, err)
	}
}

func TestVerifyQueuedLowerStepFinishesAfterLaterFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rejected := make(chan struct{})
	var attempts atomic.Int32
	err := runImageVerifySteps(ctx, []string{"lower", "later", "never"}, 2, func(ctx context.Context, _ string, index int) error {
		switch index {
		case 0:
			if attempts.Add(1) == 1 {
				close(rejected)
				return &admissionError{"VM count"}
			}
			if ctx.Err() != nil {
				return errors.New("lower retry was canceled")
			}
			return errors.New("lower failure")
		case 1:
			<-rejected
			return errors.New("later failure")
		default:
			t.Error("started a step after failure")
			return nil
		}
	})
	if err == nil || err.Error() != "verify step 0: lower failure" || attempts.Load() != 2 {
		t.Fatal(attempts.Load(), err)
	}
}

func TestVerifyAllCapacityRejectionsTerminate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan struct{}, 2)
	var initial atomic.Int32
	var calls atomic.Int32
	err := runImageVerifySteps(ctx, []string{"first", "second"}, 2, func(ctx context.Context, _ string, _ int) error {
		calls.Add(1)
		if initial.Add(1) <= 2 {
			started <- struct{}{}
			for initial.Load() < 2 {
				select {
				case <-started:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		return &admissionError{"memory budget"}
	})
	if err == nil || err.Error() != "verify step 0: node capacity exhausted: memory budget" || calls.Load() > 4 {
		t.Fatal(calls.Load(), err)
	}
}

func TestVerifyParallelFromEnv(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int
	}{{"", 8}, {"1", 1}, {"16", 16}, {" 2 ", 2}, {"0", 8}, {"-1", 8}, {"17", 8}, {"bad", 8}} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("NAOKI_VERIFY_PARALLEL", tc.value)
			if got := verifyParallelFromEnv(); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}
