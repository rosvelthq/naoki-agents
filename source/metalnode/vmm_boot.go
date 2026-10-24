package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// watchedVMM owns one VMM generation and its sole waiter. Boot, readoption,
// rollback and destroy carry this reference, never a lookup by recycled PID.
type watchedVMM struct {
	process  *processRef
	done     chan struct{}
	err      error
	stopMu   sync.Mutex
	stopped  bool
	retained bool
}

func launchedVMM(cmd *exec.Cmd) *watchedVMM {
	state := &watchedVMM{process: &processRef{pid: cmd.Process.Pid, handle: cmd.Process}, done: make(chan struct{})}
	go func() { state.err = cmd.Wait(); close(state.done) }()
	return state
}

func watchVMM(ctx context.Context, state *watchedVMM, cancel context.CancelFunc) *watchedVMM {
	go func() {
		select {
		case <-ctx.Done():
		case <-state.done:
			cancel()
		}
	}()
	return state
}

func stopFirecracker(state *watchedVMM) error {
	if state == nil || state.process == nil {
		return nil
	}
	state.stopMu.Lock()
	defer state.stopMu.Unlock()
	if state.stopped {
		return nil
	}
	if err := state.process.signal(syscall.SIGKILL); err != nil {
		return err
	}
	if state.done != nil {
		<-state.done
	} else {
		if err := waitPinnedExit(state.process.handle); err != nil {
			return err
		}
		if p, ok := state.process.handle.(*os.Process); ok {
			_, _ = p.Wait()
		}
	}
	state.process.release()
	state.stopped = true
	return nil
}

func vmmBootError(state *watchedVMM, fallback error) error {
	select {
	case <-state.done:
		return fmt.Errorf("VMM exited during boot: %v", state.err)
	default:
		return fallback
	}
}
