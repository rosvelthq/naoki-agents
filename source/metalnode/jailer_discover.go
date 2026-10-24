package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type jailProcess struct {
	Root   string // dirIdentity of the process root
	UID    int
	GID    int
	Cgroup string
}

// dirIdentity names a directory by device and inode, following symlinks.
var dirIdentity = func(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() {
		return "", fmt.Errorf("%s: not a directory", path)
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino), nil
}

var readJailProcess = func(pid int) (jailProcess, error) {
	var p jailProcess
	// The jailer pivots into the chroot inside its own mount namespace, so
	// readlink on /proc/<pid>/root yields "/". Identify the root by inode.
	root, err := dirIdentity(fmt.Sprintf("/proc/%d/root", pid))
	if err != nil {
		return p, err
	}
	p.Root = root
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return p, err
	}
	p.UID, p.GID = -1, -1
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 5 {
			continue
		}
		if fields[0] != "Uid:" && fields[0] != "Gid:" {
			continue
		}
		for _, value := range fields[2:] {
			if value != fields[1] {
				return p, fmt.Errorf("inconsistent process credentials")
			}
		}
		n, err := strconv.Atoi(fields[1])
		if err != nil {
			return p, err
		}
		if fields[0] == "Uid:" {
			p.UID = n
		} else {
			p.GID = n
		}
	}
	raw, err = os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return p, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if path, ok := strings.CutPrefix(line, "0::/"); ok {
			p.Cgroup = path
		}
	}
	return p, nil
}

func cmdlineOption(args []string, key, value string) bool {
	for i, arg := range args {
		if arg == key+"="+value || (arg == key && i+1 < len(args) && args[i+1] == value) {
			return true
		}
	}
	return false
}

func jailedCmdlineMatch(cmdline string, j *vmJail) bool {
	args := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	return len(args) > 0 && filepath.Base(args[0]) == filepath.Base(j.ExecFile) &&
		cmdlineOption(args, "--id", j.ID) && cmdlineOption(args, "--config-file", "/resources/config.json")
}

func jailedProcessMatch(pid int, cmdline string, j *vmJail) bool {
	if !jailedCmdlineMatch(cmdline, j) {
		return false
	}
	p, err := readJailProcess(pid)
	if err != nil {
		return false
	}
	root, err := dirIdentity(j.root())
	return err == nil && p.Root == root && p.UID == j.UID && p.GID == j.GID && p.Cgroup == filepath.Join(j.ParentCgroup, j.ID)
}

// findJailedPID is an observation only; signalling callers retain the reference.
func findJailedPID(j *vmJail) (int, error) {
	ref, err := findJailedProcess(j)
	if ref == nil {
		return 0, err
	}
	defer ref.release()
	return ref.pid, nil
}

func findJailedProcess(j *vmJail) (*processRef, error) {
	pids, err := listProcPIDs()
	if err != nil {
		return nil, err
	}
	for _, pid := range pids {
		ambiguous := false
		ref, err := pinProcess(pid, func(pid int, cmd string) bool {
			args := strings.Split(strings.TrimRight(cmd, "\x00"), "\x00")
			if !cmdlineOption(args, "--id", j.ID) {
				return false
			}
			if jailedProcessMatch(pid, cmd, j) {
				return true
			}
			ambiguous = true
			return false
		})
		if err == nil {
			return ref, nil
		}
		if ambiguous {
			return nil, fmt.Errorf("jail %s process %d identity could not be verified", j.ID, pid)
		}
	}
	return nil, nil
}

func gcOrphanJails(keep map[string]struct{}) {
	jails, err := allJails()
	if err != nil {
		log.Printf("jail GC: %v", err)
		return
	}
	for _, j := range jails {
		if _, ok := keep[j.VMDir]; ok {
			continue
		}
		pid, err := findJailedPID(j)
		if err != nil || pid > 0 {
			keep[j.VMDir] = struct{}{}
			continue
		}
		cleanupJail(j)
	}
}
