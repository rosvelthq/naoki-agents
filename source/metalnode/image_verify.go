package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
)

func verifyParallelFromEnv() int {
	value := strings.TrimSpace(os.Getenv("NAOKI_VERIFY_PARALLEL"))
	if value == "" {
		return 8
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 16 {
		log.Printf("invalid NAOKI_VERIFY_PARALLEL %q: expected an integer from 1 to 16; using 8", value)
		return 8
	}
	return n
}

// The runner returns only after teardown releases the step's resources. Keeping
// scheduling and completion under one lock prevents launching past a failure.
func runImageVerifySteps(ctx context.Context, steps []string, parallel int, run func(context.Context, string, int) error) error {
	type task struct {
		index int
		step  string
	}
	var tasks, blocked []task
	for i, step := range steps {
		if step = strings.TrimSpace(step); step != "" {
			tasks = append(tasks, task{i, step})
		}
	}
	parallel = min(parallel, len(tasks))
	var mu sync.Mutex
	changed := sync.NewCond(&mu)
	active := make(map[int]context.CancelFunc)
	next, failed := 0, len(steps)
	var failure error
	var released, blockedAt uint64
	retrying := false
	fail := func(index int, err error) {
		if index < failed {
			failed, failure = index, err
			for i, cancel := range active {
				if i > index {
					cancel()
				}
			}
		}
	}
	launch := func(t task, retry bool) {
		stepCtx, cancel := context.WithCancel(ctx)
		active[t.index] = cancel
		startedAt := released
		if retry {
			retrying = true
		}
		go func() {
			err := run(stepCtx, t.step, t.index)
			cancel()
			mu.Lock()
			defer mu.Unlock()
			delete(active, t.index)
			if retry {
				retrying = false
			}
			var admission *admissionError
			if errors.As(err, &admission) && (len(active) > 0 || (!retry && (released > startedAt || len(blocked) > 0))) {
				blocked = append(blocked, t)
				blockedAt = released
			} else {
				// A completed sibling has released its reservation and VM. An
				// admission rejection itself does not signal available capacity.
				if !errors.As(err, &admission) {
					released++
				}
				if err != nil {
					fail(t.index, err)
				}
			}
			changed.Broadcast()
		}()
	}

	mu.Lock()
	defer mu.Unlock()
	for {
		// Retry the earliest queued step first, including lower-index steps
		// that must finish even after a later step failed.
		first := -1
		for i, t := range blocked {
			if t.index < failed && (first < 0 || t.index < blocked[first].index) {
				first = i
			}
		}
		if len(active) < parallel {
			if first >= 0 && !retrying && (len(active) == 0 || released > blockedAt) {
				t := blocked[first]
				blocked = append(blocked[:first], blocked[first+1:]...)
				blockedAt = released
				launch(t, true)
				continue
			}
			if first < 0 && !retrying && failure == nil && next < len(tasks) {
				launch(tasks[next], false)
				next++
				continue
			}
		}
		if len(active) == 0 {
			if failure != nil {
				return fmt.Errorf("verify step %d: %v", failed, failure)
			}
			return nil
		}
		changed.Wait()
	}
}
