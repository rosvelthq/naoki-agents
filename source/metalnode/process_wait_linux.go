package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
)

// A pidfd becomes readable on exit even when the process is not our child.
func waitPinnedExit(h processHandle) error {
	p, ok := h.(*os.Process)
	if !ok {
		return nil
	} // injected handle owns its simulated exit
	accessor, ok := any(p).(interface{ WithHandle(func(uintptr)) error })
	if !ok {
		return fmt.Errorf("stable process handles unavailable")
	}
	var waitErr error
	err := accessor.WithHandle(func(fd uintptr) {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		for {
			n, err := unix.Poll(fds, 2000)
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				waitErr = err
			} else if n == 0 {
				waitErr = fmt.Errorf("process did not exit")
			}
			break
		}
	})
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	if err != nil {
		return err
	}
	return waitErr
}
