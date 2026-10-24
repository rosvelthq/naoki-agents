package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOwnersLifecycleRecreateBeforeTeardown(t *testing.T) {
	bin := ownersSandbox(t)
	ready, release := ownersFIFO(t), ownersFIFO(t)
	t.Setenv("OWNERS_READY", ready.Name())
	t.Setenv("OWNERS_RELEASE", release.Name())
	// TAP removal is a host command inside cleanup, before the VM directory is
	// removed. Kill-by-port (fuser), the original boundary, is gone (OWN-03).
	ownersScript(t, bin, "sudo", "case \"$*\" in *\"link delete "+tapName("recreated", "api")+"\"*) printf x > \"$OWNERS_READY\"; read -r line < \"$OWNERS_RELEASE\";; esac\n")
	s := limitsServer()
	id := "recreated"
	vmDir := filepath.Join(dataDir, "vms", id, "api")
	p := &project{jobID: id, subnetOctet: jobSubnetOctet(id), vms: map[string]*vm{
		"api": {vmDir: vmDir, tap: tapName(id, "api"), publishedPorts: []int{18001}},
	}}
	s.projects[id] = p
	ownersWrite(t, filepath.Join(vmDir, "old"), "old disk")
	done := make(chan error, 1)
	go func() { done <- s.destroyProject(context.Background(), id) }()
	ownersAwait(t, ready)
	s.mu.Lock()
	_, stillOwned := s.projects[id]
	s.mu.Unlock()
	if stillOwned {
		_, _ = release.WriteString("continue\n")
		if err := ownersResult(t, done); err != nil {
			t.Fatal(err)
		}
		t.Log("project lifetime remains owned through teardown")
		return
	}
	next, created, err := s.lockProjectForCreate(id)
	if err != nil || !created || next == p {
		_, _ = release.WriteString("continue\n")
		_ = ownersResult(t, done)
		t.Fatalf("fixture could not recreate: created=%v err=%v", created, err)
	}
	sentinel := filepath.Join(vmDir, "new-rootfs.ext4")
	ownersWrite(t, sentinel, "new customer's disk")
	next.opMu.Unlock()
	_, _ = release.WriteString("continue\n")
	if err := ownersResult(t, done); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sentinel); os.IsNotExist(err) {
		t.Fatalf("OWN-01: old teardown deleted the replacement disk; subnet %d was also reassigned while old cleanup was active", next.subnetOctet)
	} else if err != nil {
		t.Fatal(err)
	}
}

func TestOwnersStartupTTLBeforeRegistration(t *testing.T) {
	ownersSandbox(t)
	s := limitsServer()
	p := &project{jobID: "readopted", vms: map[string]*vm{}, expiresAt: time.Now().Add(time.Hour)}
	deadline := p.expiresAt
	done := make(chan error, 1)
	registeredAtArm := false
	s.projectTimer = func(_ time.Duration, expire func()) *time.Timer {
		s.mu.Lock()
		registeredAtArm = s.projects[p.jobID] == p
		s.mu.Unlock()
		// Deliver expiry immediately at the registration/arming boundary.
		// The callback must wait for readoption's operation lock, then remove p.
		go func() { expire(); done <- nil }()
		timer := time.NewTimer(time.Hour)
		timer.Stop()
		return timer
	}
	p.opMu.Lock()
	adopted := s.registerReadoptedProject(p.jobID, p)
	p.opMu.Unlock()
	_ = ownersResult(t, done)
	if !adopted || !registeredAtArm {
		t.Fatal("OWN-15: readoption armed TTL before registration")
	}
	s.mu.Lock()
	_, survived := s.projects[p.jobID]
	s.mu.Unlock()
	if survived {
		t.Fatal("OWN-15: readoption TTL callback was consumed without expiring the registered project")
	}
	if !p.expiresAt.Equal(deadline) {
		t.Fatal("readoption changed the durable deadline")
	}
}

func TestOwnersStateStaleSnapshotWins(t *testing.T) {
	ownersSandbox(t)
	s := limitsServer()
	p := &project{jobID: "one", vms: map[string]*vm{}}
	s.projects[p.jobID] = p
	// Pause writer A after its real snapshot, mutate the live state, and
	// start writer B. The store must keep B behind A through publication.
	snapshotted, release := make(chan struct{}), make(chan struct{})
	var snapshots atomic.Int32
	s.stateStore.afterSnapshot = func() {
		if snapshots.Add(1) == 1 {
			close(snapshotted)
			<-release
		}
	}
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { s.persistState(); first <- nil }()
	<-snapshotted
	if s.stateStore.mu.TryLock() {
		s.stateStore.mu.Unlock()
		close(release)
		_ = ownersResult(t, first)
		t.Fatal("OWN-04: snapshot and publication have no transaction owner")
	}
	s.mu.Lock()
	delete(s.projects, p.jobID)
	s.mu.Unlock()
	started := make(chan struct{})
	go func() { close(started); s.persistState(); second <- nil }()
	<-started
	close(release)
	_ = ownersResult(t, first)
	_ = ownersResult(t, second)
	got, err := loadRuntimeState(runtimeStatePath())
	if err != nil {
		t.Fatal(err)
	}
	if _, stale := got.Projects[p.jobID]; stale {
		t.Fatal("OWN-04: older snapshot overwrote the newer durable deletion; no persistence generation or transaction owner")
	}
}

func TestOwnersInstanceStateLockDoesNotOwnVMDirectory(t *testing.T) {
	ownersSandbox(t)
	first, err := acquireServeLock()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	vmDir := filepath.Join(dataDir, "vms", "other-node", "api")
	ownersWrite(t, filepath.Join(vmDir, "rootfs.ext4"), "live peer disk")
	t.Setenv("NAOKI_METALNODE_STATE", filepath.Join(dataDir, "other-state.json"))
	second, err := acquireServeLock()
	if err != nil {
		t.Log("shared VM directory excludes a second serve even with a different state path")
		return
	}
	defer second.Close()
	// The two open flock handles are sufficient to simulate separate daemons.
	// The peer's TAP namespace is not in this node's discovery keep set.
	gcOrphanVMDirs(map[string]struct{}{})
	if _, err := os.Stat(vmDir); os.IsNotExist(err) {
		t.Fatal("OWN-08: different state-file locks admitted two owners of one dataDir; peer GC removed the live VM directory")
	} else if err != nil {
		t.Fatal(err)
	}
}

func TestOwnersInstanceJailUIDRangesOverlap(t *testing.T) {
	ownersSandbox(t)
	base := t.TempDir()
	c := jailConfig{Base: base, UIDMin: 300000, UIDCount: 10}
	ledgerDir := t.TempDir()
	first, err := openHostAdmission(ledgerDir, "", jailUIDInterval{Min: 300000, Count: 10})
	if err != nil {
		t.Fatal(err)
	}
	defer first.lifetime.Close()
	one, err := reserveJail(filepath.Join(dataDir, "vms", "one", "api"), c, "/test/firecracker", "system.slice/nknode.service/microvms")
	if err != nil {
		t.Fatal(err)
	}
	// Independent dataDir/registry, same host UID range, as in two processes.
	dataDir = t.TempDir()
	peer, err := openHostAdmission(ledgerDir, "g", jailUIDInterval{Min: 300005, Count: 10})
	if err != nil {
		if !strings.Contains(err.Error(), "default") || !strings.Contains(err.Error(), "g") {
			t.Fatal(err)
		}
		t.Log("overlapping peer UID interval rejected at startup", err)
		return
	}
	defer peer.lifetime.Close()
	two, err := reserveJail(filepath.Join(dataDir, "vms", "two", "api"), c, "/test/firecracker", "system.slice/nknode.service/microvms")
	if err != nil {
		t.Log("peer UID allocation was rejected")
		return
	}
	if one.UID == two.UID {
		t.Fatalf("OWN-09: independent jail registries assigned host UID %d to two live reservations", one.UID)
	}
}

// Run with -race. FIFO rendezvous places the snapshot after the unlocked field
// writes and before ensureJobBridge returns, without a Go synchronization edge
// from the writer. The reader's p.mu cannot protect writes that never take it.
func TestOwnersStateBridgeInitializationRace(t *testing.T) {
	bin := ownersSandbox(t)
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "1")
	t.Setenv("NAOKI_METALNODE_DISABLE_POD_EGRESS", "1")
	ready, release := ownersFIFO(t), ownersFIFO(t)
	t.Setenv("OWNERS_READY", ready.Name())
	t.Setenv("OWNERS_RELEASE", release.Name())
	ownersScript(t, bin, "sudo", "if [ \"$1 $2 $3\" = 'ip link add' ]; then printf x > \"$OWNERS_READY\"; read -r line < \"$OWNERS_RELEASE\"; fi\n")
	p := &project{jobID: "initializing", subnetOctet: 1, vms: map[string]*vm{}}
	s := limitsServer()
	s.projects[p.jobID] = p
	t.Log("OWN-16: ensureJobBridge writes published project fields outside p.mu while another project's persistState snapshots them")
	done := make(chan error, 1)
	go func() {
		p.opMu.Lock()
		defer p.opMu.Unlock()
		done <- ensureJobBridge(context.Background(), p)
	}()
	ownersAwait(t, ready)
	_ = s.snapshotDurableState()
	_, _ = release.WriteString("continue\n")
	if err := ownersResult(t, done); err != nil {
		t.Fatal(err)
	}
}
