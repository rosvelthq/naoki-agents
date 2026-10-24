package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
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
func buildGuestOCI(stream io.Reader, out string, config v1.Config, capBytes int64, gates ...*exportWriteGate) (string, error) {
	if capBytes <= 0 {
		return "", fmt.Errorf("invalid export byte cap")
	}
	var gate *exportWriteGate
	if len(gates) > 0 {
		gate = gates[0]
	}
	writeFile := func(path string, raw []byte) error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = (&checkedExportWriter{Writer: f, sync: f.Sync, gate: gate}).Write(raw)
		return err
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
	blobWriter := &checkedExportWriter{Writer: blob, sync: blob.Sync, gate: gate, chunk: 64 << 20}
	zw, err := newGuestExportGzip(io.MultiWriter(blobWriter, compressedHash))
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
	if err := blobWriter.settle(); err != nil {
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
		err = writeFile(filepath.Join(blobDir, digest.Hex), raw)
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
	if err := writeFile(filepath.Join(out, "oci-layout"), []byte(`{"imageLayoutVersion":"1.0.0"}`)); err != nil {
		return "", err
	}
	manifest.Platform = &v1.Platform{OS: "linux", Architecture: runtime.GOARCH}
	index, err := json.Marshal(v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: []v1.Descriptor{manifest}})
	if err != nil {
		return "", err
	}
	if err := writeFile(filepath.Join(out, "index.json"), index); err != nil {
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
	gate := &exportWriteGate{s: s}
	defer gate.close()
	if err := gate.allow(0); err != nil {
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
	digest, err = buildGuestOCI(resp.Body, layout, exportedGuestConfig(v.ociSpec, cmd), buildMaxBytes(), gate)
	if err != nil {
		return "", err
	}
	if err := s.validateGuestExport(p, root, layout); err != nil {
		return "", err
	}
	return digest, nil
}

// exportWriteGate owns outstanding output approvals (OWN-05). Charge while
// holding s.mu; release only after the actual compressed/metadata write is
// visible to statfs, so concurrent streams cannot spend the same headroom.
type exportWriteGate struct {
	s           *server
	outstanding uint64 // protected by s.mu, including asynchronous gzip output
}

func (g *exportWriteGate) allow(n int) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	charge := uint64(max(n, 0))
	if err := g.s.admitLocked(resourceCommitment{disk: charge}, true); err != nil {
		return err
	}
	g.outstanding += charge
	g.s.exportOutstanding += charge
	return nil
}

func (g *exportWriteGate) release(n uint64) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	n = min(n, g.outstanding)
	g.outstanding -= n
	g.s.exportOutstanding -= n
	g.s.releaseAdmissionLocked()
}

func (g *exportWriteGate) close() { g.release(math.MaxUint64) }

type checkedExportWriter struct {
	io.Writer
	sync func() error
	gate *exportWriteGate
	// chunk > 0 approves output ahead in chunks and syncs/releases only when
	// crossing one. Charging, syncing and publishing the host ledger on every
	// small gzip write made a 1 GiB sparse export take ~10 s instead of ~1 s.
	chunk             uint64
	approved, pending uint64
}

func (w *checkedExportWriter) Write(p []byte) (int, error) {
	if w.chunk == 0 {
		return w.writeExact(p)
	}
	need := uint64(len(p))
	if w.gate != nil && w.approved < need {
		// Bytes written since the last sync are not yet certain to be in
		// statfs; sync them before handing their charge back.
		if err := w.settle(); err != nil {
			return 0, err
		}
		ask := max(need, w.chunk)
		if err := w.gate.allow(int(ask)); err != nil {
			return 0, err
		}
		w.approved += ask
	}
	n, err := w.Writer.Write(p)
	w.approved -= min(uint64(n), w.approved)
	w.pending += uint64(n)
	return n, err
}

// settle syncs pending output and releases its charge: statfs now counts it.
// Unused approval stays outstanding until the gate closes.
func (w *checkedExportWriter) settle() error {
	if w.pending == 0 {
		return nil
	}
	if err := w.sync(); err != nil {
		return err
	}
	if w.gate != nil {
		w.gate.release(w.pending)
	}
	w.pending = 0
	return nil
}

func (w *checkedExportWriter) writeExact(p []byte) (int, error) {
	if w.gate != nil {
		if err := w.gate.allow(len(p)); err != nil {
			return 0, err
		}
	}
	n, err := w.Writer.Write(p)
	// Sync reconciles delayed allocation too. On failure retain the charge
	// until export cleanup closes the lease and removes its partial output.
	if syncErr := w.sync(); syncErr != nil {
		if err == nil {
			err = syncErr
		}
	} else if w.gate != nil {
		w.gate.release(uint64(len(p)))
	}
	return n, err
}

func buildMaxBytes() int64 {
	return int64(min(limitValue("NAOKI_NODE_BUILD_MAX_BYTES", 20<<30), uint64(math.MaxInt64-1)))
}

// validateGuestExport runs once the guest root is read-only (after the export
// stream) or the VM has stopped, so the sizes it reads are final rather than a
// snapshot of a disk the guest is still writing.
func (s *server) validateGuestExport(p *project, root, layout string) error {
	allocated, err := allocatedFileBytes(root)
	if err != nil {
		return err
	}
	if err := (buildUsage{bytes: allocated}).check(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkDiskHeadroomLocked(resourceCommitment{})
}
