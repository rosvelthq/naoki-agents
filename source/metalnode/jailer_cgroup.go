package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func validJailParent(parent string) bool {
	return parent != "" && !filepath.IsAbs(parent) && filepath.Clean(parent) == parent &&
		!strings.HasPrefix(parent, "../") && filepath.Base(parent) == "microvms" &&
		strings.HasSuffix(filepath.Base(filepath.Dir(parent)), ".service")
}

func jailServiceCgroup(raw string) (string, error) {
	for _, line := range strings.Split(raw, "\n") {
		path, ok := strings.CutPrefix(line, "0::/")
		if !ok {
			continue
		}
		if filepath.Base(path) != "supervisor" || !validJailParent(filepath.Join(filepath.Dir(path), "microvms")) {
			return "", fmt.Errorf("jailer requires systemd Delegate=yes and DelegateSubgroup=supervisor (systemd >=254)")
		}
		return filepath.Dir(path), nil
	}
	return "", fmt.Errorf("jailer requires unified cgroup v2")
}

func prepareJailCgroups() (string, error) {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", err
	}
	service, err := jailServiceCgroup(string(raw))
	if err != nil {
		return "", err
	}
	if err := prepareJailSubtree("/sys/fs/cgroup", service); err != nil {
		return "", err
	}
	return filepath.Join(service, "microvms"), nil
}

func prepareJailSubtree(root, service string) error {
	dir := filepath.Join(root, service)
	// On the first upgrade, KillMode=process leaves legacy VMs and their helpers
	// at the service root. Move those processes, without stopping them, into the
	// unbounded supervisor leaf before enabling domain controllers.
	for attempts := 0; ; attempts++ {
		raw, err := os.ReadFile(filepath.Join(dir, "cgroup.procs"))
		if err != nil {
			return err
		}
		pids := strings.Fields(string(raw))
		if len(pids) == 0 {
			break
		}
		if attempts == 10 {
			return fmt.Errorf("service cgroup remains populated; refusing to enable controllers")
		}
		for _, pid := range pids {
			err := os.WriteFile(filepath.Join(dir, "supervisor", "cgroup.procs"), []byte(pid), 0o644)
			if err != nil && !errors.Is(err, syscall.ESRCH) {
				return fmt.Errorf("move legacy PID %s: %w", pid, err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte("+cpu +memory"), 0o644); err != nil {
		return err
	}
	parent := filepath.Join(dir, "microvms")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(parent, "cgroup.subtree_control"), []byte("+cpu +memory"), 0o644)
}

func removeJailCgroup(path string) error {
	// SIGKILL of an adopted (non-child) PID returns before the kernel releases
	// its cgroup. Retry rmdir briefly; never recursively delete cgroupfs files.
	for attempt := 0; attempt < 100; attempt++ {
		err := syscall.Rmdir(path)
		if err == nil || errors.Is(err, syscall.ENOENT) {
			return nil
		}
		if !errors.Is(err, syscall.EBUSY) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("cgroup still populated: %s", path)
}
