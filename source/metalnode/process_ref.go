package main

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
)

// processHandle is acquired before reading /proc and retained until stop. A
// numeric PID is metadata only: it must never select a later incarnation.
type processHandle interface {
	Signal(os.Signal) error
	Release() error
}

var openProcessHandle = func(pid int) (processHandle, error) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return nil, err
	}
	if err := requireProcessHandle(p); err != nil {
		_ = p.Release()
		return nil, err
	}
	return p, nil
}

func checkProcessHandles() error {
	probe, err := openProcessHandle(os.Getpid())
	if err != nil {
		return fmt.Errorf("stable process handles required: %w", err)
	}
	return probe.Release()
}

func requireProcessHandle(p *os.Process) error {
	// The interface keeps builds on older Go versions fail-closed too.
	h, ok := any(p).(interface{ WithHandle(func(uintptr)) error })
	if !ok {
		return fmt.Errorf("stable process handles unavailable")
	}
	return h.WithHandle(func(uintptr) {})
}

type processRef struct {
	pid      int
	handle   processHandle
	mu       sync.Mutex
	released bool
}

func pinProcess(pid int, matches func(int, string) bool) (*processRef, error) {
	if pid <= 0 {
		return nil, os.ErrProcessDone
	}
	h, err := openProcessHandle(pid)
	if err != nil {
		return nil, err
	}
	r := &processRef{pid: pid, handle: h}
	cmd, err := readCmdline(pid)
	// Check the pinned incarnation after /proc inspection. If it exited while
	// /proc named a replacement, the old handle fails rather than adopting it.
	if err != nil || !matches(pid, cmd) || h.Signal(syscall.Signal(0)) != nil {
		r.release()
		return nil, fmt.Errorf("process %d identity unavailable", pid)
	}
	return r, nil
}

func (r *processRef) release() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.released {
		_ = r.handle.Release()
		r.released = true
	}
}

func (r *processRef) signal(sig os.Signal) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.released {
		return nil
	}
	err := r.handle.Signal(sig)
	if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func pinFirecracker(pid int, vmDir string) (*processRef, error) {
	return pinProcess(pid, func(pid int, cmd string) bool {
		j, err := readVMJail(vmDir)
		if err != nil {
			return false
		}
		if j != nil {
			return jailedProcessMatch(pid, cmd, j)
		}
		return firecrackerCmdlineMatch(cmd, vmDir)
	})
}
