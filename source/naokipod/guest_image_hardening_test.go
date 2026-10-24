//go:build linux || darwin

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

func TestGuestImportDeviceXattrsSkipped(t *testing.T) {
	im, _ := testImageImporter(t)
	ops := &recordingImageMetadata{attrs: map[string]string{}}
	im.ops = ops
	applyTestLayer(t, im, "", imageEntry{name: "device", kind: tar.TypeChar, attrs: map[string]string{"user.device": "must not open"}}, imageEntry{name: "fifo", kind: tar.TypeFifo, attrs: map[string]string{"user.fifo": "must not open"}})
	if len(ops.special) != 2 || len(ops.attrs) != 0 {
		t.Fatalf("device metadata opened: %+v", ops)
	}
}

func TestGuestImportFailureFrames(t *testing.T) {
	for _, failure := range []string{"traversal", "symlink", "diffid", "bomb"} {
		t.Run(failure, func(t *testing.T) {
			im, _ := testImageImporter(t)
			entries := []imageEntry{{name: "file", body: "ok"}}
			switch failure {
			case "traversal":
				entries = []imageEntry{{name: "../escape", body: "bad"}}
			case "symlink":
				entries = []imageEntry{{name: "link", kind: tar.TypeSymlink, link: "../../outside"}, {name: "link/escape", body: "bad"}}
			case "bomb":
				entries = []imageEntry{{name: "bomb", body: strings.Repeat("x", 1<<20)}}
				im.maxBytes = 4096
			}
			data, record := imageRecord(t, imageTar(t, entries...), "gzip")
			if failure == "diffid" {
				record.DiffID = "sha256:" + strings.Repeat("0", 64)
			}
			var wire bytes.Buffer
			if err := ecosystem.WriteGuestImageRecord(&wire, record); err != nil {
				t.Fatal(err)
			}
			wire.Write(data)
			if err := ecosystem.WriteGuestImageRecord(&wire, ecosystem.GuestImageRecord{Type: "end"}); err != nil {
				t.Fatal(err)
			}
			host, guest := net.Pipe()
			defer host.Close()
			defer guest.Close()
			_ = host.SetDeadline(time.Now().Add(3 * time.Second))
			done := make(chan error, 1)
			go func() {
				done <- runGuestImport(guest, func() error { return receiveGuestLayers(context.Background(), &wire, im) })
			}()
			rec, err := ecosystem.ReadGuestImageRecord(host)
			if err != nil || rec.Type != "error" || len(rec.Reason) == 0 || len(rec.Reason) > 512 {
				t.Fatal(rec, err)
			}
			if err := <-done; err == nil {
				t.Fatal("failure lost")
			}
			if rec.Reason != ecosystem.GuestImageErrorReason(rec.Reason) {
				t.Fatal("unsanitized reason")
			}
			if failure == "diffid" && !strings.Contains(strings.ToLower(rec.Reason), "diffid") {
				t.Fatal(rec.Reason)
			}
		})
	}
}

func TestGuestImportErrorFrameWriteIsBounded(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	start := time.Now()
	if err := runGuestImport(guest, func() error { return io.ErrUnexpectedEOF }); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("blocked sending error frame")
	}
}
