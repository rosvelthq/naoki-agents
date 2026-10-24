//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"naokiagents/services/ecosystem"
)

func pid1Mount(source, target, kind string, flags uintptr, data string) error {
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	return unix.Mount(source, target, kind, flags, data)
}

func preparePID1() error {
	for _, item := range []struct{ source, target, kind string }{{"proc", "/proc", "proc"}, {"sysfs", "/sys", "sysfs"}, {"devtmpfs", "/dev", "devtmpfs"}, {"devpts", "/dev/pts", "devpts"}} {
		// Already mounted proc/sys/dev arrive via MS_MOVE.
		if err := pid1Mount(item.source, item.target, item.kind, 0, ""); err != nil && err != unix.EBUSY {
			log.Printf("pid1 mount %s: %v", item.target, err)
		}
	}
	// Copy image-seeded /run directly into temporary tmpfs before moving it over
	// /run. No secrets or transient copies are written into the root disk.
	if err := initMountDir("/run.naoki-save"); err != nil {
		return err
	}
	if err := pid1Mount("tmpfs", "/run.naoki-save", "tmpfs", 0, ""); err != nil {
		return err
	}
	if _, err := os.Stat("/run"); err == nil {
		if err := copyRunTree("/run", "/run.naoki-save", map[uint64]string{}); err != nil {
			log.Printf("preserve /run: %v", err)
		}
	}
	if err := os.MkdirAll("/run", 0755); err != nil {
		return err
	}
	if err := unix.Mount("/run.naoki-save", "/run", "", unix.MS_MOVE, ""); err != nil {
		return err
	}
	_ = os.Remove("/run.naoki-save")
	// Image-seeded application entries survive, but readiness and the OCI spec
	// must come from this boot's host delivery, never from customer disk content.
	if err := os.RemoveAll("/run/naoki"); err != nil {
		return err
	}
	if err := os.Mkdir("/run/naoki", 0700); err != nil {
		return err
	}
	for _, target := range []string{"/tmp", "/var/tmp"} {
		if err := pid1Mount("tmpfs", target, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=1777"); err != nil {
			log.Printf("pid1 mount %s: %v", target, err)
		}
	}
	if err := pid1Mount("shm", "/dev/shm", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "size=1g"); err != nil {
		log.Printf("pid1 shm: %v", err)
	}
	for name, target := range map[string]string{"fd": "/proc/self/fd", "stdin": "/proc/self/fd/0", "stdout": "/proc/self/fd/1", "stderr": "/proc/self/fd/2"} {
		_ = os.Remove("/dev/" + name)
		_ = os.Symlink(target, "/dev/"+name)
	}
	var uts unix.Utsname
	if unix.Uname(&uts) == nil {
		_ = os.MkdirAll("/lib/modules/"+unix.ByteSliceToString(uts.Release[:]), 0755)
	}
	if err := pid1Mount("none", "/sys/fs/cgroup", "cgroup2", 0, ""); err != nil {
		_ = pid1Mount("cgroup_root", "/sys/fs/cgroup", "tmpfs", 0, "mode=755")
		for _, controller := range strings.Fields("blkio cpu cpuacct cpuset devices freezer memory net_cls net_prio perf_event pids") {
			_ = pid1Mount("cgroup", "/sys/fs/cgroup/"+controller, "cgroup", 0, controller)
		}
	}
	prep, err := os.OpenFile("/run/naoki-pod-prep.log", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer prep.Close()
	for _, name := range []string{"lo", "eth0"} {
		if err := bringLinkUp(name); err != nil {
			_, _ = fmt.Fprintf(prep, "%s: %v\n", name, err)
		}
	}
	return nil
}

func bringLinkUp(name string) error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	req, err := unix.NewIfreq(name)
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, req); err != nil {
		return err
	}
	req.SetUint16(req.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, req)
}

func copyRunTree(src, dst string, links map[uint64]string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	st := info.Sys().(*syscall.Stat_t)
	switch {
	case info.IsDir():
		if err := os.MkdirAll(dst, 0700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyRunTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name()), links); err != nil {
				return err
			}
		}
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return err
		}
	case info.Mode().IsRegular():
		if prior := links[st.Ino]; st.Nlink > 1 && prior != "" {
			if err := os.Link(prior, dst); err != nil {
				return err
			}
		} else {
			in, err := os.Open(src)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, in)
			closeErr := out.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			links[st.Ino] = dst
		}
	default:
		if err := unix.Mknod(dst, st.Mode, int(st.Rdev)); err != nil {
			return err
		}
	}
	if err := os.Lchown(dst, int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	if err := copyRunXattrs(src, dst); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		if err := os.Chmod(dst, info.Mode()); err != nil {
			return err
		}
		if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil {
			return err
		}
	}
	return nil
}

func startPID1Child(argv, env []string, dir, logPath, pidPath string, workload bool) (int, error) {
	if len(argv) == 0 {
		return 0, fmt.Errorf("empty command")
	}
	executable := argv[0]
	if !strings.Contains(executable, "/") {
		search := ""
		for _, value := range env {
			if strings.HasPrefix(value, "PATH=") {
				search = strings.TrimPrefix(value, "PATH=")
			}
		}
		executable = ""
		for _, part := range strings.Split(search, ":") {
			candidate := filepath.Join(part, argv[0])
			if !filepath.IsAbs(candidate) {
				candidate = filepath.Join(dir, candidate)
			}
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
				executable = candidate
				break
			}
		}
		if executable == "" {
			return 0, fmt.Errorf("workload executable not found in PATH")
		}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if workload {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	output, err := os.OpenFile(logPath, flags, 0644)
	if err != nil {
		return 0, err
	}
	defer output.Close()
	input, err := os.Open("/dev/null")
	if err != nil {
		return 0, err
	}
	defer input.Close()
	process, err := os.StartProcess(executable, argv, &os.ProcAttr{Dir: dir, Env: env, Files: []*os.File{input, output, output}, Sys: &syscall.SysProcAttr{Setsid: workload}})
	if err != nil {
		return 0, err
	}
	pid := process.Pid
	_ = process.Release() // PID1's single wait4 loop owns all child reaping.
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)+"\n"), 0644); err != nil {
		return pid, err
	}
	return pid, nil
}

func runGuestPID1() error {
	if err := preparePID1(); err != nil {
		return err
	}
	agent, workload, attempts := 0, 0, 0
	start := time.Now()
	nextAgent, nextWork := start, start.Add(time.Second)
	var spec ecosystem.OCIStartSpec
	var env map[string]string
	ready, done := false, false
	for {
		now := time.Now()
		if _, err := os.Stat("/run/naoki/export-request"); err == nil {
			done = true
			if err := os.WriteFile("/run/naoki/export-ready", nil, 0600); err != nil {
				return err
			}
		}
		for {
			var status unix.WaitStatus
			pid, err := unix.Wait4(-1, &status, unix.WNOHANG, nil)
			if err != nil || pid <= 0 {
				break
			}
			if pid == agent {
				agent = 0
				nextAgent = now.Add(time.Second)
			}
			if pid == workload {
				workload = 0
				nextWork = now.Add(2 * time.Second)
				logWorkloadExit(attempts)
			}
		}
		if agent == 0 && !now.Before(nextAgent) {
			var err error
			agent, err = startPID1Child([]string{"/.naoki/nkpod"}, []string{"PATH=" + workloadPath}, "/", "/run/nkpod.log", "/run/nkpod.pid", false)
			if err != nil {
				log.Printf("start nkpod: %v", err)
				nextAgent = now.Add(time.Second)
			}
		}
		if !ready && !done {
			if _, err := os.Stat("/run/naoki/runtime.env.ready"); err == nil {
				raw, err := os.ReadFile("/run/naoki/oci.json")
				if os.IsNotExist(err) {
					ready = true
				} else if err != nil {
					return err
				} else if err := json.Unmarshal(raw, &spec); err != nil {
					return err
				} else {
					ready = true
				}
				raw, err = os.ReadFile("/run/naoki/runtime.env")
				if err != nil {
					return err
				}
				env, err = ecosystem.ParseRuntimeEnv(raw)
				if err != nil {
					return err
				}
			} else if now.Sub(start) >= 300*time.Second {
				log.Print("naoki: timed out after 300s waiting for boot environment")
				logWorkloadFailure(fmt.Errorf("timed out after 300s waiting for boot environment"))
				done = true
			}
		}
		if ready && !done && workload == 0 && attempts < 5 && !now.Before(nextWork) {
			argv, environ, dir, err := workloadCommand(spec, env)
			if err != nil {
				return err
			}
			if len(argv) == 0 {
				done = true
				continue
			}
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				dir = "/"
			}
			attempts++
			workload, err = startPID1Child(argv, environ, dir, "/run/oci-workload.log", "/run/oci-workload.pid", true)
			if err != nil {
				log.Printf("start workload: %v", err)
				logWorkloadFailure(err)
				logWorkloadExit(attempts)
				nextWork = now.Add(2 * time.Second)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func logWorkloadExit(attempt int) {
	file, err := os.OpenFile("/run/oci-workload.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		_, _ = fmt.Fprintf(file, "naoki: oci-start exited (attempt %d)\n", attempt)
		_ = file.Close()
	}
}

func copyRunXattrs(src, dst string) error {
	size, err := unix.Llistxattr(src, nil)
	if err == unix.ENOTSUP {
		return nil
	}
	if err != nil {
		return err
	}
	if size == 0 {
		return nil
	}
	names := make([]byte, size)
	size, err = unix.Llistxattr(src, names)
	if err != nil {
		return err
	}
	for _, name := range strings.Split(string(names[:size]), "\x00") {
		if name == "" {
			continue
		}
		size, err := unix.Lgetxattr(src, name, nil)
		if err != nil {
			return err
		}
		value := make([]byte, size)
		size, err = unix.Lgetxattr(src, name, value)
		if err != nil {
			return err
		}
		if err := unix.Lsetxattr(dst, name, value[:size], 0); err != nil {
			return err
		}
	}
	return nil
}

func logWorkloadFailure(failure error) {
	file, err := os.OpenFile("/run/oci-workload.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		_, _ = fmt.Fprintf(file, "naoki: %v\n", failure)
		_ = file.Close()
	}
}
