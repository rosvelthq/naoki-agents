package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/klauspost/pgzip"
	"naokiagents/services/ecosystem"
)

func exportedGuestConfig(spec ecosystem.OCIStartSpec, cmd []string) v1.Config {
	env := append([]string(nil), spec.Env...)
	found := false
	for _, v := range env {
		if strings.HasPrefix(v, "PATH=") {
			found = true
			break
		}
	}
	if !found {
		env = append([]string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}, env...)
	}
	return v1.Config{Env: env, Entrypoint: spec.Entrypoint, Cmd: append([]string(nil), cmd...), WorkingDir: spec.WorkingDir, User: spec.User, ExposedPorts: spec.ExposedPorts}
}

// No layer constructor, magic detection or tar reader is involved. Even a stream
// beginning with gzip magic is raw input whose exact bytes determine the DiffID.
func buildGuestOCI(stream io.Reader, out string, config v1.Config, capBytes int64) (string, error) {
	if capBytes <= 0 {
		return "", fmt.Errorf("invalid export byte cap")
	}
	blobDir := filepath.Join(out, "blobs", "sha256")
	if err := os.MkdirAll(blobDir, 0700); err != nil {
		return "", err
	}
	blob, err := os.CreateTemp(blobDir, ".export-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(blob.Name())
	defer blob.Close()
	rawHash, compressedHash := sha256.New(), sha256.New()
	zw, err := newGuestExportGzip(io.MultiWriter(blob, compressedHash))
	if err != nil {
		return "", err
	}
	defer zw.Close()
	n, err := copyGuestExport(io.MultiWriter(zw, rawHash), io.LimitReader(stream, capBytes+1))
	if err != nil {
		return "", err
	}
	if n > capBytes {
		return "", fmt.Errorf("export byte cap exceeded: stream passed %d bytes", capBytes)
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	info, err := blob.Stat()
	if err != nil {
		return "", err
	}
	if err := blob.Close(); err != nil {
		return "", err
	}
	compressed := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", compressedHash.Sum(nil))}
	diff := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", rawHash.Sum(nil))}
	if err := os.Rename(blob.Name(), filepath.Join(blobDir, compressed.Hex)); err != nil {
		return "", err
	}
	writeBlob := func(value any, media types.MediaType) (v1.Descriptor, error) {
		raw, err := json.Marshal(value)
		if err != nil {
			return v1.Descriptor{}, err
		}
		digest := v1.Hash{Algorithm: "sha256", Hex: fmt.Sprintf("%x", sha256.Sum256(raw))}
		err = os.WriteFile(filepath.Join(blobDir, digest.Hex), raw, 0600)
		return v1.Descriptor{MediaType: media, Digest: digest, Size: int64(len(raw))}, err
	}
	cfg, err := writeBlob(v1.ConfigFile{Architecture: runtime.GOARCH, OS: "linux", Config: config, RootFS: v1.RootFS{Type: "layers", DiffIDs: []v1.Hash{diff}}}, types.OCIConfigJSON)
	if err != nil {
		return "", err
	}
	manifest, err := writeBlob(v1.Manifest{SchemaVersion: 2, MediaType: types.OCIManifestSchema1, Config: cfg, Layers: []v1.Descriptor{{MediaType: types.OCILayer, Digest: compressed, Size: info.Size()}}}, types.OCIManifestSchema1)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(out, "oci-layout"), []byte(`{"imageLayoutVersion":"1.0.0"}`), 0600); err != nil {
		return "", err
	}
	manifest.Platform = &v1.Platform{OS: "linux", Architecture: runtime.GOARCH}
	if err := writeJSONFile(filepath.Join(out, "index.json"), v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: []v1.Descriptor{manifest}}); err != nil {
		return "", err
	}
	return cfg.Digest.String(), nil
}

func newGuestExportGzip(out io.Writer) (*pgzip.Writer, error) {
	zw, err := pgzip.NewWriterLevel(out, pgzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if err := zw.SetConcurrency(1<<20, min(runtime.GOMAXPROCS(0), 8)); err != nil {
		return nil, err
	}
	return zw, nil
}

// Fill a large network read buffer, then hash/compress its slice directly.
// Peek coalesces short reads; Discard advances without copying into another buffer.
func copyGuestExport(dst io.Writer, src io.Reader) (int64, error) {
	const chunk = 256 << 10
	buffered := bufio.NewReaderSize(src, chunk)
	var total int64
	for {
		data, readErr := buffered.Peek(chunk)
		if len(data) > 0 {
			n, err := dst.Write(data)
			total += int64(n)
			if err != nil {
				return total, err
			}
			if n != len(data) {
				return total, io.ErrShortWrite
			}
			if _, err := buffered.Discard(n); err != nil {
				return total, err
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

func (s *server) exportGuestImage(ctx context.Context, p *project, v *vm, root, layout string, cmd []string) (digest string, result error) {
	guard, err := s.guestExportGuard(p, root)
	if err != nil {
		return "", err
	}
	defer func() {
		if result != nil {
			_ = os.RemoveAll(layout)
		}
	}()
	defer startPhase(ctx, "export")()
	client := v.controlClient()
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+v.controlHost(nkpodPort)+"/export", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept-Encoding", "identity")
	quiesceDone := startPhase(ctx, "export-quiesce")
	resp, err := client.Do(req)
	quiesceDone()
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if _, present := resp.Header["Content-Encoding"]; present || resp.Uncompressed {
		return "", fmt.Errorf("guest export Content-Encoding is forbidden")
	}
	if resp.Header.Get("Content-Type") != "application/x-tar" || len(resp.Header.Values("Content-Type")) != 1 {
		return "", fmt.Errorf("guest export requires Content-Type application/x-tar")
	}
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("guest export HTTP %d (untrusted): %q", resp.StatusCode, ecosystem.GuestImageErrorReason(string(raw)))
	}
	// Compression and both hashes run in the streaming copy, so these wall
	// times overlap; they are not additive phases.
	defer startPhase(ctx, "export-stream")()
	defer startPhase(ctx, "gzip-digest")()
	digest, err = buildGuestOCI(&checkedExportReader{Reader: resp.Body, check: guard.check}, layout, exportedGuestConfig(v.ociSpec, cmd), guard.capBytes)
	if err != nil {
		return "", err
	}
	if err := s.validateGuestExport(p, root, layout); err != nil {
		return "", err
	}
	return digest, nil
}

type checkedExportReader struct {
	io.Reader
	check func() error
}

func (r *checkedExportReader) Read(p []byte) (int, error) {
	if err := r.check(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

type guestExportGuard struct {
	capBytes int64
	check    func() error
}

func guestExportCap(allocated, reservation uint64) int64 {
	files := min(limitValue("NAOKI_NODE_BUILD_MAX_FILES", 2000000), uint64(ecosystem.GuestImageMaxFiles))
	overhead := files * 1024
	rootCap := addResource(addResource(allocated, allocated/10), overhead)
	return int64(min(limitValue("NAOKI_NODE_BUILD_MAX_BYTES", 20<<30), reservation, rootCap, uint64(math.MaxInt64-1)))
}
func (s *server) guestExportGuard(p *project, root string) (guestExportGuard, error) {
	allocated, err := allocatedFileBytes(root)
	if err != nil {
		return guestExportGuard{}, err
	}
	s.mu.Lock()
	reservation := s.reservations[p][""].disk
	s.mu.Unlock()
	log.Printf("guest export cap: root_allocated=%d build_output_reservation=%d cap=%d", allocated, reservation, guestExportCap(allocated, reservation))
	guard := guestExportGuard{capBytes: guestExportCap(allocated, reservation), check: func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.checkDiskHeadroomLocked(resourceCommitment{})
	}}
	if guard.capBytes <= 0 {
		return guard, fmt.Errorf("guest export requires a build output reservation")
	}
	return guard, guard.check()
}
func (s *server) validateGuestExport(p *project, root, layout string) error {
	allocated, err := allocatedFileBytes(root)
	if err != nil {
		return err
	}
	if err := (buildUsage{bytes: allocated}).check(); err != nil {
		return err
	}
	var output uint64
	err = filepath.WalkDir(layout, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		n, err := allocatedFileBytes(path)
		output = addResource(output, n)
		return err
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if addResource(allocated, output) > s.reservations[p][""].disk {
		return fmt.Errorf("guest export exceeds build output reservation after root remeasurement")
	}
	return s.checkDiskHeadroomLocked(resourceCommitment{})
}
