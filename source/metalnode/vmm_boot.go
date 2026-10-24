package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
)

type watchedVMM struct {
	process *os.Process
	done    chan struct{}
	err     error
}

var watchedVMMs sync.Map

// Own Wait for booted VMMs. Using the same os.Process for Kill avoids signalling
// a reused PID after Wait has reaped a failed jailer.
func watchVMM(ctx context.Context, pid int, cancel context.CancelFunc) *watchedVMM {
	process, err := os.FindProcess(pid)
	state := &watchedVMM{process: process, done: make(chan struct{}), err: err}
	command, captured := launchedVMMs.LoadAndDelete(pid)
	if captured {
		state.process = command.(*exec.Cmd).Process
	}
	watchedVMMs.Store(pid, state)
	go func() {
		if captured {
			state.err = command.(*exec.Cmd).Wait()
		} else if err == nil {
			status, waitErr := process.Wait()
			if waitErr != nil {
				state.err = waitErr
			} else {
				state.err = fmt.Errorf("%s", status)
			}
		}
		close(state.done)
	}()
	go func() {
		select {
		case <-ctx.Done():
		case <-state.done:
			cancel()
		}
	}()
	return state
}
func vmmBootError(state *watchedVMM, fallback error) error {
	select {
	case <-state.done:
		return fmt.Errorf("VMM exited during boot: %v", state.err)
	default:
		return fallback
	}
}
