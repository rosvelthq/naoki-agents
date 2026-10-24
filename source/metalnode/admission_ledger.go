package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// hostAdmissionLedger owns only host capacity transactions (OWN-13). The
// lifetime publisher lock distinguishes live commitments from stale JSON.
type hostAdmissionLedger struct {
	dir, name string
	lifetime  *os.File
	uids      jailUIDInterval
}

// jailUIDInterval leases the configured half-open host credential range under
// the publisher's lifetime lock (OWN-09), before any jail recovery/allocation.
type jailUIDInterval struct {
	Min   uint64 `json:"min"`
	Count uint64 `json:"count"`
}

type admissionRecord struct {
	Ready  bool            `json:"ready"` // false until startup readoption has published commitments
	Memory uint64          `json:"memory"`
	Disk   uint64          `json:"disk"` // outstanding estimates only; statfs owns written bytes
	VMs    uint64          `json:"vms"`
	UIDs   jailUIDInterval `json:"uids"`
}

func (l *hostAdmissionLedger) transaction() (*os.File, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return lockFileUntil(ctx, filepath.Join(l.dir, "admission.lock"))
}

func openHostAdmission(dir, name string, uids jailUIDInterval) (*hostAdmissionLedger, error) {
	if name == "" {
		name = "default"
	}
	if name != "default" {
		if _, err := parseInstance(name); err != nil {
			return nil, err
		}
	}
	l := &hostAdmissionLedger{dir: dir, name: name, uids: uids}
	if err := ensureHostLockDir(dir); err != nil {
		return nil, err
	}
	tx, err := l.transaction()
	if err != nil {
		return nil, err
	}
	defer tx.Close()
	f, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("admission instance %s already live: %w", name, err)
	}
	l.lifetime = f
	peers, err := l.peers()
	if err == nil {
		for peer, record := range peers {
			a, b := uids, record.UIDs
			if a.Count > 0 && b.Count > 0 && a.Min < addResource(b.Min, b.Count) && b.Min < addResource(a.Min, a.Count) {
				err = fmt.Errorf("jailer UID interval %s [%d,%d) overlaps live instance %s [%d,%d)", name, a.Min, addResource(a.Min, a.Count), peer, b.Min, addResource(b.Min, b.Count))
				break
			}
		}
	}
	// Keep the last commitment during readoption; startup republishes the actual
	// reconciled state before opening API admission. No state.json format change.
	record := admissionRecord{}
	if err == nil {
		raw, readErr := os.ReadFile(filepath.Join(dir, name+".json"))
		if readErr == nil {
			err = json.Unmarshal(raw, &record)
		} else if !os.IsNotExist(readErr) {
			err = readErr
		}
	}
	if err == nil {
		record.UIDs = uids
		record.Ready = false
		err = l.publish(record)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return l, nil
}

func (l *hostAdmissionLedger) peers() (map[string]admissionRecord, error) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return nil, err
	}
	peers := map[string]admissionRecord{}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".lock")
		if name == entry.Name() || name == "admission" || name == l.name {
			continue
		}
		f, err := os.OpenFile(filepath.Join(l.dir, entry.Name()), os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		_ = f.Close()
		if err == nil {
			continue
		} // stale publisher; ignore its JSON
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		raw, err := os.ReadFile(filepath.Join(l.dir, name+".json"))
		if err != nil {
			return nil, fmt.Errorf("live admission peer %s: %w", name, err)
		}
		var record admissionRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, fmt.Errorf("live admission peer %s: %w", name, err)
		}
		peers[name] = record
	}
	return peers, nil
}

func (l *hostAdmissionLedger) publish(record admissionRecord) error {
	record.UIDs = l.uids
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(l.dir, "."+l.name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(l.dir, l.name+".json"))
}

func (s *server) admissionRecordLocked() admissionRecord {
	total := s.committedResourcesLocked()
	return admissionRecord{Ready: true, Memory: total.memory, Disk: s.reservedDiskLocked(), VMs: total.vms}
}

// Caller holds s.mu. Publish the approved increment before returning permission
// to mutate local reservations or write output, in the same host transaction.
func (s *server) admitLocked(extra resourceCommitment, diskOnly bool) error {
	var peers resourceCommitment
	if s.admission != nil {
		tx, err := s.admission.transaction()
		if err != nil {
			return err
		}
		defer tx.Close()
		records, err := s.admission.peers()
		if err != nil {
			return err
		}
		// A peer that is still readopting keeps its last published commitments
		// (openHostAdmission preserves them), so counting those is conservative.
		// Rejecting instead would make one instance's restart fail the other's
		// admissions for as long as readoption takes.
		for _, r := range records {
			peers = peers.add(resourceCommitment{memory: r.Memory, disk: r.Disk, vms: r.VMs})
		}
	}
	var err error
	if diskOnly {
		err = s.checkDiskWithPeersLocked(extra, peers)
	} else {
		err = s.checkResourcesWithPeersLocked(extra, peers)
	}
	if err != nil {
		return err
	}
	if s.admission == nil {
		return nil
	}
	record := s.admissionRecordLocked()
	record.Memory = addResource(record.Memory, extra.memory)
	record.Disk = addResource(record.Disk, extra.disk)
	record.VMs = addResource(record.VMs, extra.vms)
	return s.admission.publish(record)
}

func (s *server) publishAdmissionLocked() error {
	if s.admission == nil {
		return nil
	}
	tx, err := s.admission.transaction()
	if err != nil {
		return err
	}
	defer tx.Close()
	return s.admission.publish(s.admissionRecordLocked())
}

func (s *server) releaseAdmissionLocked() {
	if err := s.publishAdmissionLocked(); err != nil {
		// Leaving the previous, larger commitment is conservative; never hide a
		// failed publication by clearing the lifetime lock while this node serves.
		log.Printf("release host admission: %v", err)
	}
}
