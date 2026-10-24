package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"naokiagents/services/ecosystem"
)

func ledgerServer(t *testing.T, dir, name string, uids jailUIDInterval) *server {
	t.Helper()
	ledger, err := openHostAdmission(dir, name, uids)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ledger.lifetime.Close() })
	s := limitsServer()
	s.admission = ledger
	s.mu.Lock()
	err = s.publishAdmissionLocked()
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAdmissionLedgerConcurrentReservationAndRelease(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	nodes := []*server{ledgerServer(t, dir, "", jailUIDInterval{}), ledgerServer(t, dir, "g", jailUIDInterval{})}
	for _, s := range nodes {
		s.hostRAM = func() (uint64, error) { return 2 << 30, nil }
	}
	projects := []*project{{vms: map[string]*vm{}}, {vms: map[string]*vm{}}}
	unit := []ecosystem.WireUnitSpec{{Name: "api", Memory: 1 << 30}}
	start, results := make(chan struct{}), make(chan int, 2)
	var wg sync.WaitGroup
	for i, s := range nodes {
		wg.Go(func() {
			<-start
			if s.reserveResources(projects[i], unit) == nil {
				results <- i
			} else {
				results <- -1
			}
		})
	}
	close(start)
	wg.Wait()
	a, b := <-results, <-results
	if (a >= 0) == (b >= 0) {
		t.Fatalf("wanted one winner: %d %d", a, b)
	}
	winner := max(a, b)
	nodes[winner].releaseResources(projects[winner])
	loser := 1 - winner
	if err := nodes[loser].reserveResources(projects[loser], unit); err != nil {
		t.Fatal("release did not restore peer headroom", err)
	}
}

func TestAdmissionLedgerDiskExportsAndStalePublishers(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	a, b := ledgerServer(t, dir, "", jailUIDInterval{}), ledgerServer(t, dir, "g", jailUIDInterval{})
	stat := func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 100, free: 30, inodes: 100, freeInodes: 100}, nil
	}
	a.statFilesystem, b.statFilesystem = stat, stat
	ga, gb := &exportWriteGate{s: a}, &exportWriteGate{s: b}
	defer ga.close()
	defer gb.close()
	if err := ga.allow(8); err != nil {
		t.Fatal(err)
	}
	if err := gb.allow(8); err == nil {
		t.Fatal("peer spent outstanding export headroom")
	}
	ga.release(8)
	if err := gb.allow(8); err != nil {
		t.Fatal("release still charged", err)
	}
	// Closing only the lifetime lock models a dead publisher with stale JSON.
	if err := b.admission.lifetime.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ga.allow(8); err != nil {
		t.Fatal("stale peer still charged", err)
	}
}

func TestAdmissionLedgerUIDIntervalsAndReadoption(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	first := ledgerServer(t, dir, "", jailUIDInterval{Min: 300000, Count: 10})
	if peer, err := openHostAdmission(dir, "g", jailUIDInterval{Min: 299999, Count: 2}); err == nil {
		_ = peer.lifetime.Close()
		t.Fatal("different minima hid overlap")
	} else if !strings.Contains(err.Error(), "default [300000,300010)") || !strings.Contains(err.Error(), "g [299999,300001)") {
		t.Fatal(err)
	}
	adjacent := ledgerServer(t, dir, "g", jailUIDInterval{Min: 300010, Count: 10})
	if duplicate, err := openHostAdmission(dir, "g", jailUIDInterval{}); err == nil {
		_ = duplicate.lifetime.Close()
		t.Fatal("two live publishers for one instance")
	}
	// A restored VM's memory is published even though it has no boot reservation;
	// its physical disk must not become another disk reservation.
	first.projects["restored"] = &project{jobID: "restored", vms: map[string]*vm{"api": {resources: resourceCommitment{memory: 2 << 30, disk: 1024}}}}
	first.mu.Lock()
	err := first.publishAdmissionLocked()
	first.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record admissionRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	if record.Memory != 2<<30 || record.VMs != 1 || record.Disk != 0 || record.UIDs.Count != 10 {
		t.Fatalf("record=%+v", record)
	}
	adjacent.hostRAM = func() (uint64, error) { return 2 << 30, nil }
	if err := adjacent.reserveResources(&project{vms: map[string]*vm{}}, []ecosystem.WireUnitSpec{{Name: "api"}}); err == nil {
		t.Fatal("readopted memory ignored")
	}
	if err := first.admission.lifetime.Close(); err != nil {
		t.Fatal(err)
	}
	stale, err := openHostAdmission(dir, "h", jailUIDInterval{Min: 300000, Count: 10})
	if err != nil {
		t.Fatal("stale UID registration rejected", err)
	}
	_ = stale.lifetime.Close()
}

func TestAdmissionLedgerCountsReadoptingPeerAndFailsClosedOnPublish(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	s := ledgerServer(t, dir, "", jailUIDInterval{})
	ram, _ := fakeHostRAM()
	// A peer restarting keeps its last commitments while it readopts: they
	// must still count, but its restart must not fail this instance's work.
	if err := os.WriteFile(filepath.Join(dir, "g.json"), []byte(fmt.Sprintf(`{"memory":%d}`, ram)), 0o600); err != nil {
		t.Fatal(err)
	}
	peer, err := openHostAdmission(dir, "g", jailUIDInterval{})
	if err != nil {
		t.Fatal(err)
	}
	p := &project{vms: map[string]*vm{}}
	unit := []ecosystem.WireUnitSpec{{Name: "api"}}
	if err := s.reserveResources(p, unit); err == nil || !strings.Contains(err.Error(), "memory budget") {
		t.Fatalf("readopting peer's last commitments ignored: %v", err)
	}
	if err := peer.publish(admissionRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := s.reserveResources(p, unit); err != nil {
		t.Fatalf("readopting peer blocked admission: %v", err)
	}
	s.releaseResources(p)
	_ = peer.lifetime.Close()
	path := filepath.Join(dir, "default.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.reserveResources(p, unit); err == nil {
		t.Fatal("accepted reservation without publishing it")
	}
	if len(s.reservations) != 0 {
		t.Fatal("failed publish mutated local reservations")
	}
}

// /run/lock is world-writable: a coordination dir another user could write
// (or swap for a symlink) would let them hold or forge every instance's locks.
func TestHostLockDirMustBePrivate(t *testing.T) {
	base := t.TempDir()
	good := filepath.Join(base, "good")
	if err := ensureHostLockDir(good); err != nil {
		t.Fatal(err)
	}
	open := filepath.Join(base, "open")
	if err := os.Mkdir(open, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := ensureHostLockDir(open); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(open); err != nil || info.Mode().Perm()&0o022 != 0 {
		t.Fatalf("own lock dir left writable by group or others: %v %v", info.Mode(), err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	if err := ensureHostLockDir(link); err == nil {
		t.Fatal("accepted a symlinked lock dir")
	}
}
