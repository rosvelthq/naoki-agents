package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1"
)

func TestExportLeaseReconcilesVisibleWrites(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	used := uint64(70)
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 100, free: 100 - used, inodes: 100, freeInodes: 100}, nil
	}
	gate := &exportWriteGate{s: s}
	var dst bytes.Buffer
	writer := &checkedExportWriter{Writer: &dst, gate: gate, sync: func() error { used += uint64(dst.Len()); return nil }}
	if _, err := writer.Write(make([]byte, 8)); err != nil {
		t.Fatal(err)
	}
	if s.exportOutstanding != 0 {
		t.Fatal("written bytes still reserved")
	}
	if err := gate.allow(2); err != nil {
		t.Fatal("visible output double counted", err)
	}
	gate.close()
	if err := gate.allow(3); err == nil {
		t.Fatal("statfs usage ignored")
	}
}

func TestExportLeaseCountsCompressionAndMetadata(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	// A tiny input compresses successfully, but its OCI metadata cannot fit.
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 100, free: 100, inodes: 100, freeInodes: 100}, nil
	}
	gate := &exportWriteGate{s: s}
	defer gate.close()
	if _, err := buildGuestOCI(bytes.NewReader([]byte("x")), t.TempDir(), v1.Config{}, 1024, gate); err == nil {
		t.Fatal("metadata bypassed output admission")
	}
	// The gzip framing for an empty stream also requires disk headroom.
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 10, free: 10, inodes: 100, freeInodes: 100}, nil
	}
	if _, err := buildGuestOCI(bytes.NewReader(nil), t.TempDir(), v1.Config{}, 1024, gate); err == nil {
		t.Fatal("gzip output bypassed admission")
	}
}

func TestExportLeaseRetainsFailedSyncUntilCleanup(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	gate := &exportWriteGate{s: s}
	var dst bytes.Buffer
	writer := &checkedExportWriter{Writer: &dst, gate: gate, sync: func() error { return errors.New("sync failed") }}
	if _, err := writer.Write(make([]byte, 8)); err == nil {
		t.Fatal("sync failure hidden")
	}
	if s.exportOutstanding != 8 {
		t.Fatal("unreconciled charge dropped")
	}
	gate.close()
	if s.exportOutstanding != 0 {
		t.Fatal("cleanup leaked charge")
	}
}

// Many small gzip writes must not each cost a sync and two ledger publishes.
func TestExportLeaseChunksSmallWrites(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	gate := &exportWriteGate{s: s}
	defer gate.close()
	syncs := 0
	var dst bytes.Buffer
	writer := &checkedExportWriter{Writer: &dst, gate: gate, chunk: 1 << 20, sync: func() error { syncs++; return nil }}
	for range 1000 {
		if _, err := writer.Write(make([]byte, 1024)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.settle(); err != nil {
		t.Fatal(err)
	}
	if syncs > 2 {
		t.Fatalf("%d syncs for 1000 small writes inside one chunk", syncs)
	}
	if s.exportOutstanding > 1<<20 {
		t.Fatalf("outstanding %d exceeds one approved chunk", s.exportOutstanding)
	}
}
