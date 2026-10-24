package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A socat child can keep the same argv after its listener has disappeared.
// Readoption must verify that the pinned process actually holds a listening fd.
var ownsForwardListener = processOwnsTCPListener

func processOwnsTCPListener(pid, port int) bool {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/tcp", pid))
	if err != nil {
		return false
	}
	inodes := map[string]struct{}{}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[3] != "0A" {
			continue
		}
		_, hexPort, ok := strings.Cut(fields[1], ":")
		n, err := strconv.ParseUint(hexPort, 16, 16)
		if ok && err == nil && int(n) == port {
			inodes["socket:["+fields[9]+"]"] = struct{}{}
		}
	}
	dir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if _, ok := inodes[target]; err == nil && ok {
			return true
		}
	}
	return false
}

// forwardLease owns a socat incarnation and its port reservation. Socat runs in
// its own session so forwards and live connections survive node replacement.
type forwardLease struct {
	port      int
	processes []*processRef
	done      chan struct{}
	mu        sync.Mutex
	closed    bool
}

var errForwardListen = errors.New("socat did not acquire listener")
var signalForwardGroup = func(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }

func startPortForward(hostPort int, podIP string, podPort int) (*forwardLease, error) {
	if podPort < 1 || podPort > 65535 || podPort == nkpodPort {
		releaseHostPort(hostPort)
		return nil, fmt.Errorf("invalid application port %d", podPort)
	}
	cmd := exec.Command("socat", socatPublishListenArg(hostPort), fmt.Sprintf("TCP:%s:%d", podIP, podPort))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		releaseHostPort(hostPort)
		return nil, err
	}
	// Start supplied the pinned handle before any /proc observation. Never
	// reopen the numeric PID after validating its listener.
	ref := &processRef{pid: cmd.Process.Pid, handle: cmd.Process}
	f := &forwardLease{port: hostPort, processes: []*processRef{ref}, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(f.done) }()
	if err := f.waitForListener(); err != nil {
		// A failed bind grants no ownership over the port's existing listener.
		f.stop(false)
		releaseHostPort(hostPort)
		return nil, err
	}
	return f, nil
}

func (f *forwardLease) waitForListener() error {
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	ref := f.processes[0]
	for {
		if ownsForwardListener(ref.pid, f.port) && ref.handle.Signal(syscall.Signal(0)) == nil {
			return nil
		}
		select {
		case <-f.done:
			return fmt.Errorf("%w on port %d: process exited", errForwardListen, f.port)
		case <-deadline.C:
			return fmt.Errorf("%w on port %d: timed out", errForwardListen, f.port)
		case <-poll.C:
		}
	}
}

func (f *forwardLease) stop(group bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	f.closed = true
	for _, ref := range f.processes {
		ref.mu.Lock()
		if !ref.released {
			pgid, err := syscall.Getpgid(ref.pid)
			if group && err == nil && pgid == ref.pid && ref.handle.Signal(syscall.Signal(0)) == nil {
				// Linux has no pidfd killpg. The pinned leader must still be alive
				// immediately before signalling its session's forked connections.
				// A leader exit and PGID reuse between this probe and killpg is
				// still possible; never signal a group after a failed probe.
				_ = signalForwardGroup(ref.pid)
			}
			_ = ref.handle.Signal(syscall.SIGKILL)
		}
		ref.mu.Unlock()
		if f.done != nil {
			<-f.done // the sole Wait must finish before releasing its handle
		} else {
			_ = waitPinnedExit(ref.handle)
		}
		ref.release()
	}
}

func stopPortForward(hostPort int, f *forwardLease) {
	if f != nil {
		f.stop(true)
	}
	releaseHostPort(hostPort)
}

func allocatePortForward(podIP string, podPort int) (*forwardLease, error) {
	attempted := make(map[int]bool)
	for {
		hostPort, err := allocateHostPortExcept(attempted)
		if err != nil {
			return nil, err
		}
		attempted[hostPort] = true
		f, err := startPortForward(hostPort, podIP, podPort)
		if err == nil || !errors.Is(err, errForwardListen) {
			return f, err
		}
		// Another process may win after the allocator's probe. Try each port
		// once, without evicting the winner or retrying that same port forever.
	}
}

func reclaimForwardProcesses(keep map[int]struct{}) {
	pids, err := listProcPIDs()
	if err != nil {
		return
	}
	for _, pid := range pids {
		port := 0
		ref, err := pinProcess(pid, func(pid int, cmd string) bool {
			args := strings.Split(strings.TrimRight(cmd, "\x00"), "\x00")
			if len(args) != 3 {
				return false
			}
			listen := strings.Split(args[1], ",")[0]
			port, _ = strconv.Atoi(strings.TrimPrefix(listen, "TCP-LISTEN:"))
			if _, retained := keep[port]; retained || port < portMin || port > portMax {
				return false
			}
			ip, target, err := net.SplitHostPort(strings.TrimPrefix(args[2], "TCP:"))
			podPort, _ := strconv.Atoi(target)
			// A peer can share the publish range but has a different guest /16.
			if err != nil || net.ParseIP(ip).To4() == nil || !strings.HasPrefix(ip, subnetPrefix()) {
				return false
			}
			return forwardCmdlineMatch(cmd, port, ip, podPort) && ownsForwardListener(pid, port)
		})
		if err == nil {
			stopPortForward(port, &forwardLease{port: port, processes: []*processRef{ref}})
		}
	}
}
