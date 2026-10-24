package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// ensureHostLockDir creates a host coordination directory that only its
// owner can write. /run/lock itself is world-writable, so a pre-created or
// group-writable directory would let any local user hold or forge the locks
// and ledgers that node instances use to coordinate.
func ensureHostLockDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("host lock dir %s is not a directory", dir)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("host lock dir %s is not owned by this user", dir)
	}
	// Our own directory, e.g. created under a permissive umask: tighten it.
	if perm := info.Mode().Perm(); perm&0o022 != 0 {
		return os.Chmod(dir, perm&^0o022)
	}
	return nil
}

func lockFileUntil(ctx context.Context, path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	// Bounded retries are for flock contention only; no operation relies on timing.
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
