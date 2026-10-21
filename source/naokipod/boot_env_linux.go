//go:build linux

package main

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func prepareBootEnvDir(dir string) error {
	if os.Geteuid() != 0 {
		return errors.New("boot environment requires root")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("boot environment directory is not a directory")
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(dir, &fs); err != nil {
		return err
	}
	if fs.Type != unix.TMPFS_MAGIC {
		if err := unix.Mount("tmpfs", dir, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "mode=0700"); err != nil {
			return err
		}
		if err := unix.Statfs(dir, &fs); err != nil {
			return err
		}
		if fs.Type != unix.TMPFS_MAGIC {
			return errors.New("boot environment requires tmpfs")
		}
	}
	if err := os.Chown(dir, 0, 0); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}
