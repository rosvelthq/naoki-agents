package main

import (
	"sync"
	"testing"

	"naokiagents/services/ecosystem"
)

type ownersBlockedWriter struct {
	entered chan<- struct{}
	proceed <-chan struct{}
}

func TestOwnersAdmissionTwoNodesReserveSameHostRAM(t *testing.T) {
	isolateLimits(t)
	var committed uint64
	dir := t.TempDir()
	for _, name := range []string{"", "g"} {
		s := limitsServer()
		ledger, err := openHostAdmission(dir, name, jailUIDInterval{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ledger.lifetime.Close() })
		s.admission = ledger
		s.mu.Lock()
		err = s.publishAdmissionLocked()
		s.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		s.hostRAM = func() (uint64, error) { return 2 << 30, nil }
		p := &project{vms: map[string]*vm{}}
		if err := s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "api", Memory: 1 << 30}}); err != nil {
			t.Log("host-wide admission rejected the overlapping commitment", err)
			return
		}
		committed += s.reservations[p]["api"].memory
	}
	if committed > percent(2<<30, 85) {
		t.Fatalf("OWN-13: two independent nodes reserved %d bytes against one host's %d-byte memory budget", committed, percent(2<<30, 85))
	}
}

func (r ownersBlockedWriter) Write(p []byte) (int, error) {
	r.entered <- struct{}{}
	<-r.proceed
	return len(p), nil
}

func TestOwnersAdmissionExportApprovalsSpendSameHeadroom(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	// 70 used, 80 allowed: one eight-byte chunk fits, two do not.
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 100, free: 30, inodes: 100, freeInodes: 100}, nil
	}
	entered := make(chan struct{}, 2)
	proceed := make(chan struct{})
	done := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			r := &checkedExportWriter{Writer: ownersBlockedWriter{entered, proceed}, gate: &exportWriteGate{s: s}, sync: func() error { return nil }}
			_, err := r.Write(make([]byte, 8))
			done <- err
		})
	}
	// Both successful gate checks reach the blocked output before either writes.
	// A rejected check instead arrives on done. No scheduler timing is assumed.
	approved := 0
	for range 2 {
		select {
		case <-entered:
			approved++
		case <-done:
		}
	}
	close(proceed)
	wg.Wait()
	if approved == 2 {
		t.Fatal("OWN-05: two export flows approved 16 bytes against 10 bytes of headroom; approvals carry no outstanding reservation")
	}
}
