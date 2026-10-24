package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func guestFuzzBudget(t *testing.T) func() {
	t.Helper()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	watchdog := time.AfterFunc(2*time.Second, func() { panic("fuzz input exceeded 2 seconds") })
	return func() {
		watchdog.Stop()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("input took %s, limit 2s", elapsed)
		}
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
			t.Errorf("input allocated %d bytes, limit %d", allocated, 64<<20)
		}
	}
}

func FuzzGuestExportResponse(f *testing.F) {
	for _, body := range [][]byte{nil, []byte("opaque tar fixture"), {0x1f, 0x8b, 8, 0}, {0x28, 0xb5, 0x2f, 0xfd}, bytes.Repeat([]byte("x"), 4097)} {
		for _, flags := range []uint8{0, 1, 2, 4, 8} {
			f.Add(body, "application/x-tar", "gzip", flags)
		}
	}
	for _, contentType := range []string{"", "application/gzip", "application/x-tar; charset=utf-8", "application/x-tar, application/x-tar"} {
		f.Add([]byte("body"), contentType, "", uint8(0))
	}
	f.Fuzz(func(t *testing.T, body []byte, contentType, encoding string, flags uint8) {
		defer guestFuzzBudget(t)()
		s, p, root, out := exportFixture(t)
		// The shared fixture reserves space using a 1 MiB root. Shrink it
		// before setting the cap, which also applies to remeasured root bytes.
		if err := os.Truncate(root, 0); err != nil {
			t.Fatal(err)
		}
		// A small cap exercises cap-1, cap and cap+1 without large allocations.
		t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "4096")
		header := http.Header{"Content-Type": {contentType}}
		if flags&1 != 0 {
			header["Content-Encoding"] = []string{encoding}
		}
		if flags&2 != 0 {
			header.Add("Content-Type", contentType)
		}
		if flags&4 != 0 {
			delete(header, "Content-Type")
		}
		if flags&8 != 0 {
			header["Content-Encoding"] = []string{""}
		}
		fakeExportAgent(t, header, body, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, exportErr := s.exportGuestImage(ctx, p, &vm{}, root, out, nil)
		// net/http normalizes whitespace and CR/LF in serialized field values.
		// Assert exact admission only when serialization preserves the value.
		if !strings.ContainsAny(contentType, "\r\n") && strings.TrimSpace(contentType) == contentType {
			wantSuccess := flags&15 == 0 && contentType == "application/x-tar" && len(body) <= 4096
			if wantSuccess != (exportErr == nil) {
				t.Fatalf("admission: flags=%d type=%q bytes=%d err=%v", flags, contentType, len(body), exportErr)
			}
		}
		if exportErr != nil {
			if _, err := os.Lstat(out); !os.IsNotExist(err) {
				t.Fatalf("failed response left output: %v", err)
			}
			return
		}
		image, err := singleOCILayoutImage(out)
		if err != nil {
			t.Fatal(err)
		}
		config, err := image.ConfigFile()
		if err != nil {
			t.Fatal(err)
		}
		wantDiffID := fmt.Sprintf("sha256:%x", sha256.Sum256(body))
		if len(config.RootFS.DiffIDs) != 1 || config.RootFS.DiffIDs[0].String() != wantDiffID {
			t.Fatal("export changed the raw body DiffID")
		}
		layers, err := image.Layers()
		if err != nil || len(layers) != 1 {
			t.Fatalf("layers: %v", err)
		}
		stream, err := layers[0].Uncompressed()
		if err != nil {
			t.Fatal(err)
		}
		defer stream.Close()
		raw, err := io.ReadAll(io.LimitReader(stream, 4097))
		if err != nil || !bytes.Equal(raw, body) || len(raw) > 4096 {
			t.Fatalf("export body or cap mismatch: %v", err)
		}
	})
}
