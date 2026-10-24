package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"naokiagents/services/ecosystem"
)

type guestImageSource struct {
	image     v1.Image
	manifest  *v1.Manifest
	config    v1.ConfigFile
	digest    string
	rawConfig []byte
}

var resolveGuestImage = func(ctx context.Context, refString string) (*guestImageSource, error) {
	ref, err := parseOCIReference(refString)
	if err != nil {
		return nil, err
	}
	image, err := remote.Image(ref, remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain), remote.WithPlatform(v1.Platform{OS: "linux", Architecture: runtime.GOARCH}))
	if err != nil {
		return nil, err
	}
	return inspectGuestImage(image)
}

type guestResolveKey struct{}

// One request resolves each image reference once: admission and the boot both
// need it, and every resolve is several registry round trips. The cache lives
// only as long as the request, so a moved tag is seen by the next request.
type guestResolveCache struct {
	mu      sync.Mutex
	entries map[string]*guestImageSource
}

func withGuestResolveCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, guestResolveKey{}, &guestResolveCache{entries: map[string]*guestImageSource{}})
}

func resolveGuestImageOnce(ctx context.Context, ref string) (*guestImageSource, error) {
	cache, _ := ctx.Value(guestResolveKey{}).(*guestResolveCache)
	if cache == nil {
		return resolveGuestImage(ctx, ref)
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if source, ok := cache.entries[ref]; ok {
		return source, nil
	}
	source, err := resolveGuestImage(ctx, ref)
	if err != nil {
		return nil, err
	}
	cache.entries[ref] = source
	return source, nil
}

func inspectGuestImage(image v1.Image) (*guestImageSource, error) {
	m, err := image.Manifest()
	if err != nil {
		return nil, err
	}
	if m.Config.Digest.Algorithm != "sha256" || !validDiskHash(m.Config.Digest.Hex) || m.Config.Size < 0 || m.Config.Size > ecosystem.BootSpecMaxBytes || len(m.Layers) > 4096 {
		return nil, fmt.Errorf("OCI metadata limit")
	}
	raw, err := image.RawConfigFile()
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != m.Config.Size {
		return nil, fmt.Errorf("config size mismatch")
	}
	if err := verifyGuestBlob(bytes.NewReader(raw), io.Discard, m.Config); err != nil {
		return nil, err
	}
	var config v1.ConfigFile
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	if config.OS != "linux" || config.Architecture != runtime.GOARCH || config.RootFS.Type != "layers" || len(config.RootFS.DiffIDs) != len(m.Layers) {
		return nil, fmt.Errorf("invalid image platform/rootfs")
	}
	digest, err := image.Digest()
	if err != nil {
		return nil, err
	}
	if digest.Algorithm != "sha256" {
		return nil, fmt.Errorf("unsupported manifest digest")
	}
	var total int64
	for i, d := range m.Layers {
		if d.Digest.Algorithm != "sha256" || !validDiskHash(d.Digest.Hex) || d.Size < 0 || d.Size > ecosystem.GuestImageMaxBytes || d.Size > ecosystem.GuestImageMaxBytes-total || config.RootFS.DiffIDs[i].Algorithm != "sha256" || !validDiskHash(config.RootFS.DiffIDs[i].Hex) {
			return nil, fmt.Errorf("invalid layer descriptor")
		}
		total += d.Size
	}
	return &guestImageSource{image: image, manifest: m, config: config, digest: digest.String(), rawConfig: raw}, nil
}

func guestStartSpec(c v1.Config) ecosystem.OCIStartSpec {
	return ecosystem.OCIStartSpec{Entrypoint: c.Entrypoint, Cmd: c.Cmd, Env: c.Env, WorkingDir: c.WorkingDir, User: c.User, ExposedPorts: c.ExposedPorts}
}

func guestTemplateRootfsPath(digest string) string {
	return filepath.Join(templatesDir(), fmt.Sprintf("guest-import-%d", ecosystem.GuestImportRev), runtime.GOARCH, fmt.Sprintf("%x", sha256.Sum256([]byte(digest))), "rootfs.ext4")
}

type guestPhotoMetadata struct {
	Start       ecosystem.OCIStartSpec `json:"start"`
	Manifest    string                 `json:"manifest"`
	ImportRev   int                    `json:"importRev"`
	Arch        string                 `json:"arch"`
	LogicalSize int64                  `json:"logicalSize"`
}

type guestImportSession struct {
	phaseCtx     context.Context
	phaseDone    func()
	source       *guestImageSource
	template     string
	lock         *sync.RWMutex
	cache        string
	releaseBlobs func()
	listener     net.Listener
	beforePhoto  func() error
}

func (s *guestImportSession) close() {
	defer func() {
		if s.phaseDone != nil {
			s.phaseDone()
			s.phaseDone = nil
		}
	}()
	if s.listener != nil {
		s.listener.Close()
	}
	if s.releaseBlobs != nil {
		s.releaseBlobs()
		s.releaseBlobs = nil
		_, budget := ociCacheConfig()
		keep := map[string]struct{}{s.source.manifest.Config.Digest.String(): {}}
		for _, d := range s.source.manifest.Layers {
			keep[d.Digest.String()] = struct{}{}
		}
		if err := enforceOCICacheBudget(s.cache, budget, keep); err != nil {
			fmt.Fprintf(os.Stderr, "OCI cache eviction: %v\n", err)
		}
	}
	if s.lock != nil {
		s.lock.Unlock()
		s.lock = nil
	}
}
func guestImportRootMB(requested int) (int, error) {
	floor := 8192
	if value := os.Getenv("NAOKI_GUEST_IMPORT_ROOT_MB"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 64 || n > 32768 {
			return 0, fmt.Errorf("invalid NAOKI_GUEST_IMPORT_ROOT_MB")
		}
		floor = n
	}
	if requested < 0 || requested > 32768 {
		return 0, fmt.Errorf("guest import root exceeds 32768 MiB")
	}
	return floor, nil
}

// The caller holds this session through the photo handshake, on the booting VM.
// Waiters acquire the same lock and observe the complete published directory.
func prepareGuestImage(ctx context.Context, image, root string, sizeMB int, clone func(string) error, reserve ...func(uint64) error) (*guestImportSession, ecosystem.OCIStartSpec, error) {
	id := templateBaseName(image)[6:22]
	if scope, ok := ctx.Value(phaseKey{}).(phaseScope); ok {
		id = scope.id
	}
	ctx = withPhases(ctx, "import", id)
	totalDone := startPhase(ctx, "total")
	transferred := false
	defer func() {
		if !transferred {
			totalDone()
		}
	}()
	resolveDone := startPhase(ctx, "template-resolve")
	source, err := resolveGuestImageOnce(ctx, image)
	resolveDone()
	if err != nil {
		return nil, ecosystem.OCIStartSpec{}, err
	}
	session := &guestImportSession{phaseCtx: ctx, phaseDone: totalDone, source: source, template: guestTemplateRootfsPath(source.digest)}
	transferred = true
	spec := guestStartSpec(source.config.Config)
	// Warm path: an existing photo only needs the read lock, shared with other
	// boots of the same image. A missing photo falls through to the write lock.
	if lock := templateLock(session.template); lock.TryRLock() {
		if _, err := os.Stat(session.template); err == nil {
			err := validateGuestPhoto(session.template, source.digest)
			if err == nil {
				touchTemplateLRU(session.template)
				err = clone(session.template)
			}
			lock.RUnlock()
			session.close()
			return nil, spec, err
		}
		lock.RUnlock()
	}
	lockDone := startPhase(ctx, "template-lock-wait")
	session.lock = templateLock(session.template)
	for !session.lock.TryLock() {
		select {
		case <-ctx.Done():
			lockDone()
			session.phaseDone()
			return nil, ecosystem.OCIStartSpec{}, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	lockDone()
	success := false
	defer func() {
		if !success {
			session.close()
		}
	}()
	if _, err := os.Stat(session.template); err == nil {
		if err := validateGuestPhoto(session.template, source.digest); err != nil {
			return nil, spec, err
		}
		touchTemplateLRU(session.template)
		err = clone(session.template)
		session.close()
		return nil, spec, err
	} else if !os.IsNotExist(err) {
		return nil, spec, err
	}
	sizeMB, err = guestImportRootMB(sizeMB)
	if err != nil {
		return nil, spec, err
	}
	if len(reserve) > 0 {
		if err := reserve[0](uint64(sizeMB) << 20); err != nil {
			return nil, spec, err
		}
	}
	workDone := startPhase(ctx, "work-disk")
	err = createGuestWorkDisk(root, sizeMB)
	workDone()
	if err != nil {
		return nil, spec, err
	}
	pullDone := startPhase(ctx, "template-pull")
	err = session.cacheInputs()
	pullDone()
	if err != nil {
		return nil, spec, err
	}
	success = true
	return session, spec, nil
}
func validateGuestPhoto(template, digest string) error {
	file, err := os.Open(filepath.Join(filepath.Dir(template), "metadata.json"))
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, ecosystem.BootSpecMaxBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > ecosystem.BootSpecMaxBytes {
		return fmt.Errorf("photo metadata too large")
	}
	var m guestPhotoMetadata
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	info, err := os.Stat(template)
	if err != nil {
		return err
	}
	if m.Manifest != digest || m.Arch != runtime.GOARCH || m.ImportRev != ecosystem.GuestImportRev || m.LogicalSize != info.Size() {
		return fmt.Errorf("photo metadata mismatch")
	}
	return nil
}

func (s *guestImportSession) cacheInputs() error {
	dir, _ := ociCacheConfig()
	if dir == "" {
		dir = filepath.Join(dataDir, "oci-cache")
	}
	s.cache = dir
	hashes := map[string]struct{}{s.source.manifest.Config.Digest.String(): {}}
	for _, d := range s.source.manifest.Layers {
		hashes[d.Digest.String()] = struct{}{}
	}
	release, err := lockOCILayers(dir, hashes)
	if err != nil {
		return err
	}
	s.releaseBlobs = release
	if err := cacheGuestBlob(dir, s.source.manifest.Config, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(s.source.rawConfig)), nil }); err != nil {
		return err
	}
	for _, d := range s.source.manifest.Layers {
		if err := cacheGuestBlob(dir, d, func() (io.ReadCloser, error) {
			layer, err := s.source.image.LayerByDigest(d.Digest)
			if err != nil {
				return nil, err
			}
			return layer.Compressed()
		}); err != nil {
			return err
		}
	}
	touchOCILayerLRU(dir, hashes)
	return nil
}

// This deliberately bypasses cache.Layer: its Digest/DiffID methods may inflate
// a file based on its magic. A cached blob here is always opaque compressed data.
func cacheGuestBlob(dir string, d v1.Descriptor, open func() (io.ReadCloser, error)) error {
	dest := ociCacheFilePath(dir, d.Digest.String())
	if f, err := os.Open(dest); err == nil {
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if info.Size() != d.Size {
			return fmt.Errorf("cached blob size mismatch")
		}
		return verifyGuestBlob(f, io.Discard, d)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".guest-blob-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	r, err := open()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := verifyGuestBlob(r, f, d); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != d.Size {
		return fmt.Errorf("blob size mismatch")
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), dest)
}

func (s *guestImportSession) listen(vmDir string, jail *vmJail) error {
	socket := vmVsockPath(vmDir) + "_" + strconv.Itoa(ecosystem.GuestImportPort)
	if jail != nil {
		socket = filepath.Join(jail.root(), jailVsockPath) + "_" + strconv.Itoa(ecosystem.GuestImportPort)
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	s.listener = listener
	if jail != nil {
		if err := os.Chown(socket, jail.UID, jail.GID); err != nil {
			return err
		}
	}
	return os.Chmod(socket, 0600)
}
func (s *guestImportSession) serve(ctx context.Context, root string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { s.listener.Close() })
	defer stop()
	acceptDone := startPhase(s.phaseCtx, "guest-connect")
	conn, err := s.listener.Accept()
	acceptDone()
	if err != nil {
		return err
	}
	defer conn.Close()
	stopConn := context.AfterFunc(ctx, func() { conn.Close() })
	defer stopConn()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	if err := s.streamLayers(conn); err != nil {
		return err
	}
	if s.beforePhoto != nil {
		if err := s.beforePhoto(); err != nil {
			return err
		}
	}
	photoDone := startPhase(s.phaseCtx, "photo-copy")
	err = publishGuestPhoto(root, s.template, guestPhotoMetadata{Start: guestStartSpec(s.source.config.Config), Manifest: s.source.digest, ImportRev: ecosystem.GuestImportRev, Arch: runtime.GOARCH})
	photoDone()
	if err != nil {
		return err
	}
	takenDone := startPhase(s.phaseCtx, "photo-taken")
	err = ecosystem.WriteGuestImageRecord(conn, ecosystem.GuestImageRecord{Type: "photo-taken"})
	takenDone()
	if err != nil {
		return err
	}
	s.close()
	return nil
}

func publishGuestPhoto(root, template string, metadata guestPhotoMetadata) error {
	parent := filepath.Dir(filepath.Dir(template))
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".photo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	photo := filepath.Join(stage, "rootfs.ext4")
	if err := cloneGuestRootfs(root, photo, 0); err != nil {
		return err
	}
	info, err := os.Stat(photo)
	if err != nil {
		return err
	}
	metadata.LogicalSize = info.Size()
	if err := writeJSONFile(photo+".oci.json", metadata.Start); err != nil {
		return err
	}
	if err := writeJSONFile(filepath.Join(stage, "metadata.json"), metadata); err != nil {
		return err
	}
	for _, p := range []string{photo, photo + ".oci.json", filepath.Join(stage, "metadata.json"), stage} {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		err = f.Sync()
		f.Close()
		if err != nil {
			return err
		}
	}
	if err := os.Rename(stage, filepath.Dir(template)); err != nil {
		return err
	}
	f, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func verifyGuestBlob(src io.Reader, dst io.Writer, d v1.Descriptor) error {
	if d.Size < 0 || d.Size > ecosystem.GuestImageMaxBytes || d.Digest.Algorithm != "sha256" || !validDiskHash(d.Digest.Hex) {
		return fmt.Errorf("invalid blob descriptor")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, d.Size+1))
	if err != nil {
		return err
	}
	if n != d.Size || fmt.Sprintf("%x", hash.Sum(nil)) != d.Digest.Hex {
		return fmt.Errorf("compressed blob size/digest mismatch")
	}
	return nil
}

// Read the final frame concurrently: a rejected layer must interrupt a host
// blocked writing its remaining compressed bytes, without hiding the reason.
func (s *guestImportSession) streamLayers(conn net.Conn) (result error) {
	type reply struct {
		record ecosystem.GuestImageRecord
		err    error
	}
	replies := make(chan reply, 1)
	go func() {
		rec, err := ecosystem.ReadGuestImageRecord(conn)
		if err != nil || rec.Type != "import-done" {
			_ = conn.SetWriteDeadline(time.Now())
		}
		replies <- reply{rec, err}
	}()
	defer func() {
		if result != nil {
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		}
		importDone := startPhase(s.phaseCtx, "import-done-wait")
		response := <-replies
		importDone()
		if response.err == nil && response.record.Type == "error" {
			result = fmt.Errorf("guest import error (untrusted): %q", ecosystem.GuestImageErrorReason(response.record.Reason))
		} else if result == nil {
			if response.err != nil {
				result = response.err
			} else if response.record.Type != "import-done" {
				result = fmt.Errorf("expected import-done")
			}
		}
	}()
	for i, d := range s.source.manifest.Layers {
		layerDone := startPhase(s.phaseCtx, fmt.Sprintf("layer-%d-stream", i))
		rec := ecosystem.GuestImageRecord{Type: "layer", MediaType: string(d.MediaType), Digest: d.Digest.String(), Size: d.Size, DiffID: s.source.config.RootFS.DiffIDs[i].String()}
		if err := ecosystem.WriteGuestImageRecord(conn, rec); err != nil {
			layerDone()
			return err
		}
		f, err := os.Open(ociCacheFilePath(s.cache, d.Digest.String()))
		if err != nil {
			layerDone()
			return err
		}
		_, err = io.CopyN(conn, f, d.Size)
		f.Close()
		layerDone()
		if err != nil {
			return err
		}
	}
	if err := ecosystem.WriteGuestImageRecord(conn, ecosystem.GuestImageRecord{Type: "end"}); err != nil {
		return err
	}
	return nil
}

func (s *guestImportSession) serveAndConnect(ctx context.Context, root, tap, bridge string) error {
	if err := s.serve(ctx, root); err != nil {
		return err
	}
	if err := connectTapToBridge(ctx, tap, bridge); err != nil {
		return fmt.Errorf("connect imported VM network: %w", err)
	}
	return nil
}
