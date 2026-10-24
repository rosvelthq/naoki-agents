package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadoptionDeadlineCrossedBeforeRegistration(t *testing.T) {
	ownersSandbox(t)
	s := limitsServer()
	vmDir := filepath.Join(dataDir, "vms", "expired", "api")
	ownersWrite(t, filepath.Join(vmDir, "rootfs.ext4"), "old disk")
	p := &project{
		jobID: "expired", expiresAt: time.Now().Add(-time.Second),
		vms: map[string]*vm{"api": {vmDir: vmDir}},
	}
	s.projectTimer = func(time.Duration, func()) *time.Timer {
		t.Fatal("already expired readoption armed a timer")
		return nil
	}
	p.opMu.Lock()
	adopted := s.registerReadoptedProject(p.jobID, p)
	p.opMu.Unlock()
	if adopted || len(s.projects) != 0 {
		t.Fatal("readoption published an already expired project")
	}
	if _, err := os.Stat(vmDir); !os.IsNotExist(err) {
		t.Fatalf("expired runtime was not cleaned up: %v", err)
	}
}
