package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// ownersProcessHandle models a pinned incarnation independently of its PID.
type ownersProcessHandle struct {
	alive, killed, released bool
	killAttempts            int
	afterCheck              func()
}

func (h *ownersProcessHandle) Signal(sig os.Signal) error {
	if sig != syscall.Signal(0) {
		h.killAttempts++
	}
	if !h.alive {
		return os.ErrProcessDone
	}
	if sig != syscall.Signal(0) {
		h.killed = true
		h.alive = false
	}
	if sig == syscall.Signal(0) && h.afterCheck != nil {
		h.afterCheck()
	}
	return nil
}
func (h *ownersProcessHandle) Release() error { h.released = true; return nil }

func TestOwnersProcessReadoptedIdentityExpiresBeforeKill(t *testing.T) {
	ownersSandbox(t)
	child, _ := ownersChild(t)
	vmDir := t.TempDir()
	previous, oldOpen := readCmdline, openProcessHandle
	t.Cleanup(func() { readCmdline, openProcessHandle = previous, oldOpen })
	old := &ownersProcessHandle{alive: true}
	old.afterCheck = func() { old.alive = false } // reuse after identity/liveness, before kill
	opens := 0
	openProcessHandle = func(pid int) (processHandle, error) {
		opens++
		if opens == 1 {
			return old, nil
		}
		return child.Process, nil // reopening would select the unrelated replacement
	}
	readCmdline = func(pid int) (string, error) {
		if opens != 1 {
			t.Fatal("identity read before pinning the process")
		}
		return "firecracker\x00--config-file\x00" + filepath.Join(vmDir, "config.json"), nil
	}
	cleanupDurableVMResources(durableVM{FcPID: child.Process.Pid, VmDir: vmDir, Tap: "ntaabbccdd"})
	if opens != 1 || old.killAttempts != 1 || old.killed || !old.released || !processAlive(child.Process.Pid) {
		t.Fatalf("OWN-02: cleanup selected a replacement process: opens=%d old=%+v", opens, old)
	}
}

func TestOwnersProcessDNSStoredPIDHasNoIdentity(t *testing.T) {
	ownersSandbox(t)
	child, finish := ownersChild(t)
	// A persisted sudo PID now names this unrelated, test-owned process group.
	stopJobDNS(&project{dnsmasqPID: child.Process.Pid})
	// Wait is the deterministic acknowledgement of signal delivery, not a sleep.
	err := finish()
	if err != nil {
		t.Fatalf("OWN-02: DNS teardown killed an unrelated stored PID/process group: %v", err)
	}
}

func TestOwnersProcessScannedDNSPIDHasNoIdentity(t *testing.T) {
	ownersSandbox(t)
	child, finish := ownersChild(t)
	oldOpen, oldRead, oldList := openProcessHandle, readCmdline, listProcPIDs
	t.Cleanup(func() { openProcessHandle, readCmdline, listProcPIDs = oldOpen, oldRead, oldList })
	old := &ownersProcessHandle{alive: true}
	opens := 0
	openProcessHandle = func(int) (processHandle, error) {
		opens++
		if opens == 1 {
			return old, nil
		}
		return child.Process, nil
	}
	listProcPIDs = func() ([]int, error) { return []int{child.Process.Pid}, nil }
	readCmdline = func(int) (string, error) {
		return "dnsmasq\x00--interface=br-n123\x00--listen-address=10.57.1.1\x00", nil
	}
	refs := findDNSByGateway("10.57.1.1")
	if len(refs) != 1 {
		t.Fatal("DNS discovery did not retain its process")
	}
	old.alive = false // reuse after scan, before signalling
	killDNS(refs[0])
	if err := finish(); err != nil || opens != 1 || !old.released {
		t.Fatalf("OWN-02: scanned DNS identity was not retained through signalling: %v opens=%d", err, opens)
	}
}

func TestOwnersPortForeignListenerKilled(t *testing.T) {
	bin := ownersSandbox(t)
	child, finish := ownersChild(t)
	t.Setenv("OWNERS_FOREIGN_PID", fmt.Sprint(child.Process.Pid))
	// Fake fuser models the port->PID lookup after a foreign service acquires
	// the probed port. Only this test's child can be signalled.
	ownersScript(t, bin, "fuser", "test \"$1\" = -k\ntest \"$2\" = 18007/tcp\nkill -KILL \"$OWNERS_FOREIGN_PID\"\n")
	// Socat loses the bind race and exits; argv alone is never listener proof.
	ownersScript(t, bin, "socat", "exit 1\n")
	previous := ownsForwardListener
	t.Cleanup(func() { ownsForwardListener = previous })
	ownsForwardListener = func(int, int) bool { return false }
	lease, err := startPortForward(18007, "10.57.1.2", 8022)
	if err == nil || lease != nil {
		t.Fatal("bind contention must be rejected")
	}
	defer releaseHostPort(18007)
	if err := finish(); err != nil {
		t.Fatalf("OWN-03: forward startup killed the foreign listener that won the probe-to-bind gap: %v", err)
	}
}

func TestOwnersDNSRefreshStopsHostService(t *testing.T) {
	bin := ownersSandbox(t)
	trace := filepath.Join(t.TempDir(), "commands")
	t.Setenv("OWNERS_TRACE", trace)
	ownersScript(t, bin, "sudo", "printf '%s\\n' \"$*\" >> \"$OWNERS_TRACE\"\nif [ \"$1\" = dnsmasq ]; then exit 2; fi\n")
	p := &project{jobID: "project", bridge: "br-n123", vms: map[string]*vm{"api": {podIP: "10.57.1.2"}}}
	// Host-service commands run synchronously inside refreshJobDNS; only the
	// project dnsmasq is asynchronous. The fixture resolver exits at once, but
	// on a loaded machine it can outlive dnsStartGrace, so the outcome of the
	// refresh is not the assertion -- the command trace is.
	_ = refreshJobDNS(context.Background(), p)
	stopJobDNS(p)
	raw, err := os.ReadFile(trace)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "systemctl stop dnsmasq") {
		t.Fatal("OWN-07: a project DNS refresh stopped the host-owned dnsmasq service")
	}
}

func TestOwnersProcessTrackedHandleHolds(t *testing.T) {
	ownersSandbox(t)
	child, _ := ownersChild(t)
	// Boot retains the original exec.Cmd handle through its sole waiter.
	state := launchedVMM(child)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watchVMM(ctx, state, cancel)
	if state.process.handle != child.Process {
		t.Fatal("tracked VMM lost its original process handle")
	}
	if err := stopFirecracker(state); err != nil {
		t.Fatal(err)
	}
	if err := state.process.handle.Signal(syscall.Signal(0)); err == nil {
		t.Fatal("tracked child survived stop")
	}
	t.Log("holds: launched/watched VMMs retain the exec.Cmd process handle through Wait and Kill")
}

func TestOwnersProcessJailedDiscoveryReturnsUnpinnedPID(t *testing.T) {
	ownersSandbox(t)
	child, finish := ownersChild(t)
	j := &vmJail{ID: "test-jail", Base: t.TempDir(), ExecFile: "/test/firecracker", UID: 300000, GID: 300000, ParentCgroup: "system.slice/nknode.service/microvms"}
	oldPIDs, oldCmd, oldProcess, oldIdentity := listProcPIDs, readCmdline, readJailProcess, dirIdentity
	t.Cleanup(func() {
		listProcPIDs, readCmdline, readJailProcess, dirIdentity = oldPIDs, oldCmd, oldProcess, oldIdentity
	})
	listProcPIDs = func() ([]int, error) { return []int{child.Process.Pid}, nil }
	readCmdline = func(int) (string, error) {
		return "firecracker\x00--id\x00test-jail\x00--config-file\x00/resources/config.json\x00", nil
	}
	dirIdentity = func(string) (string, error) { return "1:2", nil }
	readJailProcess = func(int) (jailProcess, error) {
		return jailProcess{Root: "1:2", UID: j.UID, GID: j.GID, Cgroup: filepath.Join(j.ParentCgroup, j.ID)}, nil
	}
	oldOpen := openProcessHandle
	t.Cleanup(func() { openProcessHandle = oldOpen })
	old := &ownersProcessHandle{alive: true}
	opens := 0
	openProcessHandle = func(int) (processHandle, error) {
		opens++
		if opens == 1 {
			return old, nil
		}
		return child.Process, nil
	}
	ref, err := findJailedProcess(j)
	if err != nil || ref == nil || ref.pid != child.Process.Pid {
		t.Fatalf("fixture discovery: ref=%v err=%v", ref, err)
	}
	old.alive = false
	// Recycle the numeric PID after discovery. Recovery must keep the
	// verified handle through stop, including its root and credential checks.
	readCmdline = func(int) (string, error) { return "unrelated\x00", nil }
	if err := stopDiskHelper(&watchedVMM{process: ref}); err != nil {
		t.Fatal(err)
	}
	if err := finish(); err != nil || opens != 1 || !old.released {
		t.Fatalf("OWN-02: helper recovery killed a replacement after jailed discovery returned an unpinned PID: %v", err)
	}
}

func TestOwnersProcessTrackedPIDCollisionKillsNewGeneration(t *testing.T) {
	ownersSandbox(t)
	child, _ := ownersChild(t)
	pid := child.Process.Pid
	// After a watched VM exits and is reaped, its map entry and vm.fcPID can
	// remain until DELETE. Model that previous incarnation at the new child's
	// numeric PID; only the new child's real process handle is signalable.
	exited := make(chan struct{})
	close(exited)
	old := &watchedVMM{process: &processRef{pid: pid, handle: &ownersProcessHandle{}}, done: exited}
	// Old and new generations share numeric metadata, but cleanup carries old.
	cleanupVM(&vm{fcPID: pid, process: old})
	if !processAlive(pid) {
		t.Fatalf("OWN-02: stale VM cleanup selected the new generation's tracked process handle by reused PID: %s", child.ProcessState)
	}
}
