package main

import (
	"fmt"
	"syscall"
	"testing"
)

func TestForwardReadoptionRetainsProcessGeneration(t *testing.T) {
	oldOwns, oldGroup := ownsForwardListener, signalForwardGroup
	t.Cleanup(func() { ownsForwardListener, signalForwardGroup = oldOwns, oldGroup })
	signalForwardGroup = func(int) error { t.Error("dead pinned leader must not authorize killpg"); return nil }
	ownsForwardListener = func(int, int) bool { return true }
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
	readCmdline = func(int) (string, error) { return "socat\x00TCP-LISTEN:18009,fork\x00TCP:10.57.1.2:8022", nil }
	lease, err := ensurePortForward(18009, "10.57.1.2", 8022)
	if err != nil {
		t.Fatal(err)
	}
	old.alive = false
	stopPortForward(18009, lease)
	if err := finish(); err != nil || opens != 1 || !old.released || old.killAttempts != 1 {
		t.Fatalf("replacement signalled: err=%v opens=%d old=%+v", err, opens, old)
	}
}

func TestForwardReadoptionRequiresOwnedListener(t *testing.T) {
	oldOpen, oldRead, oldList, oldOwns := openProcessHandle, readCmdline, listProcPIDs, ownsForwardListener
	t.Cleanup(func() {
		openProcessHandle, readCmdline, listProcPIDs, ownsForwardListener = oldOpen, oldRead, oldList, oldOwns
	})
	handle := &ownersProcessHandle{alive: true}
	openProcessHandle = func(int) (processHandle, error) { return handle, nil }
	listProcPIDs = func() ([]int, error) { return []int{42}, nil }
	readCmdline = func(int) (string, error) { return "socat\x00TCP-LISTEN:18009,fork\x00TCP:10.57.1.2:8022", nil }
	ownsForwardListener = func(int, int) bool { return false }
	if f := adoptPortForward(18009, "10.57.1.2", 8022); f != nil {
		t.Fatal("adopted argv without a listening socket")
	}
	if !handle.released || handle.killed {
		t.Fatalf("unowned process mutated or leaked: %+v", handle)
	}
}

func TestForwardStartOwnsSocatSession(t *testing.T) {
	bin := ownersSandbox(t)
	ready, block := ownersFIFO(t), ownersFIFO(t)
	ownersScript(t, bin, "socat", fmt.Sprintf("printf x > %q\nread -r line < %q\n", ready.Name(), block.Name()))
	oldOwns, oldGroup := ownsForwardListener, signalForwardGroup
	t.Cleanup(func() { ownsForwardListener, signalForwardGroup = oldOwns, oldGroup })
	ownsForwardListener = func(pid, port int) bool {
		ownersAwait(t, ready)
		return port == 18009
	}
	lease, err := startPortForward(18009, "10.57.1.2", 8022)
	if err != nil {
		t.Fatal(err)
	}
	defer stopPortForward(18009, lease)
	ref := lease.processes[0]
	if pgid, err := syscall.Getpgid(ref.pid); err != nil || pgid != ref.pid {
		t.Fatalf("forward must run in its own session: pgid=%d err=%v", pgid, err)
	}
	groups := 0
	signalForwardGroup = func(pid int) error {
		groups++
		if pid != ref.pid || ref.handle.Signal(syscall.Signal(0)) != nil {
			t.Error("group signal without a live pinned leader")
		}
		return oldGroup(pid)
	}
	stopPortForward(18009, lease)
	stopPortForward(18009, lease)
	if groups != 1 || !ref.released {
		t.Fatalf("groups=%d released=%v", groups, ref.released)
	}
	select {
	case <-lease.done:
	default:
		t.Fatal("socat not reaped")
	}
}

func TestForwardAllocationRetriesBindContention(t *testing.T) {
	bin := ownersSandbox(t)
	block := ownersFIFO(t)
	ownersScript(t, bin, "socat", fmt.Sprintf("case \"$1\" in TCP-LISTEN:18009,*) exit 1 ;; esac\nread -r line < %q\n", block.Name()))
	oldOwns, oldFree := ownsForwardListener, hostPortFree
	oldMin, oldMax := portMin, portMax
	t.Cleanup(func() { ownsForwardListener, hostPortFree = oldOwns, oldFree; portMin, portMax = oldMin, oldMax })
	portMin, portMax = 18009, 18010
	ownsForwardListener = func(_, port int) bool { return port == 18010 }
	hostPortFree = func(int) bool { return true } // both probes precede the competing bind
	lease, err := allocatePortForward("10.57.1.2", 8022)
	if err != nil {
		t.Fatal(err)
	}
	defer stopPortForward(lease.port, lease)
	if lease.port != 18010 {
		t.Fatalf("allocated %d after losing port 18009", lease.port)
	}
	portMu.Lock()
	reserved := usedPorts[18009]
	portMu.Unlock()
	if reserved {
		t.Fatal("failed socat retained its reservation")
	}
}

func TestForwardRangeGCVerifiesPinnedListeners(t *testing.T) {
	ownersSandbox(t)
	oldOpen, oldRead, oldList, oldOwns := openProcessHandle, readCmdline, listProcPIDs, ownsForwardListener
	t.Cleanup(func() {
		openProcessHandle, readCmdline, listProcPIDs, ownsForwardListener = oldOpen, oldRead, oldList, oldOwns
	})
	cmds := []string{
		"foreign\x00TCP-LISTEN:18009,fork\x00TCP:10.57.1.2:8022",
		"socat\x00TCP-LISTEN:18010,fork\x00TCP:10.57.1.2:8022", // no listener
		"socat\x00TCP-LISTEN:18011,fork\x00TCP:10.57.1.2:8022", // retained
		"socat\x00TCP-LISTEN:18012,fork\x00TCP:10.58.1.2:8022", // peer subnet
		"socat\x00TCP-LISTEN:18013,fork\x00TCP:10.57.1.2:8022", // owned orphan
	}
	handles := make([]*ownersProcessHandle, len(cmds))
	for i := range handles {
		handles[i] = &ownersProcessHandle{alive: true}
	}
	// These fake PIDs never select an OS signal; all signals use the handles.
	listProcPIDs = func() ([]int, error) { return []int{10000001, 10000002, 10000003, 10000004, 10000005}, nil }
	openProcessHandle = func(pid int) (processHandle, error) { return handles[pid-10000001], nil }
	readCmdline = func(pid int) (string, error) { return cmds[pid-10000001], nil }
	ownsForwardListener = func(pid, port int) bool { return port != 18010 }
	reclaimPublishPortRangeExcept(map[int]struct{}{18011: {}})
	for i, h := range handles {
		if !h.released || h.killed != (i == 4) {
			t.Fatalf("process %d: %+v", i, h)
		}
	}
}
