package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1"
)

func TestGuestExportParallelGzipStandardStream(t *testing.T) {
	// Cross several compression blocks, including a partial final block.
	raw := bytes.Repeat([]byte("\x1f\x8b\x08\x00opaque raw export bytes\x00\xff"), 170003)
	out := t.TempDir()
	if _, err := buildGuestOCI(bytes.NewReader(raw), out, v1.Config{}, int64(len(raw))); err != nil {
		t.Fatal(err)
	}
	img, err := singleOCILayoutImage(out)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := img.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	layer := manifest.Layers[0]
	compressed, err := os.ReadFile(filepath.Join(out, "blobs", "sha256", layer.Digest.Hex))
	if err != nil {
		t.Fatal(err)
	}
	if layer.Digest.String() != fmt.Sprintf("sha256:%x", sha256.Sum256(compressed)) || layer.Size != int64(len(compressed)) {
		t.Fatal("compressed digest or size changed")
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	decoded, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(decoded, raw) {
		t.Fatalf("standard gzip did not recover raw bytes: %v", err)
	}
	config, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if config.RootFS.DiffIDs[0].String() != fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) {
		t.Fatal("raw DiffID changed")
	}
}
