package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/cache"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

const (
	defaultOCICacheDir      = "/var/lib/naoki/oci-cache"
	defaultOCICacheMaxBytes = 20 << 30 // 20 GiB
)

func resolveOCIImage(ctx context.Context, imageRef string) (v1.Image, error) {
	ref, err := parseOCIReference(imageRef)
	if err != nil {
		return nil, err
	}
	img, err := remote.Image(ref,
		remote.WithContext(ctx),
		remote.WithAuthFromKeychain(authn.DefaultKeychain),
		remote.WithPlatform(v1.Platform{OS: "linux", Architecture: runtime.GOARCH}),
	)
	if err != nil {
		return nil, fmt.Errorf("fetch image %q: %w", imageRef, err)
	}
	config, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("read image config %q: %w", imageRef, err)
	}
	if (config.OS != "" && config.OS != "linux") || (config.Architecture != "" && config.Architecture != runtime.GOARCH) {
		imageOS, imageArchitecture := config.OS, config.Architecture
		if imageOS == "" {
			imageOS = "linux"
		}
		if imageArchitecture == "" {
			imageArchitecture = runtime.GOARCH
		}
		return nil, fmt.Errorf("image is %s/%s, node is linux/%s", imageOS, imageArchitecture, runtime.GOARCH)
	}
	return img, nil
}

func parseOCIReference(imageRef string) (name.Reference, error) {
	ref, err := name.ParseReference(imageRef)
	if err != nil {
		return nil, fmt.Errorf("parse image reference %q: %w", imageRef, err)
	}
	if !insecureOCIRegistry(ref.Context().RegistryStr()) {
		return ref, nil
	}
	ref, err = name.ParseReference(imageRef, name.Insecure)
	if err != nil {
		return nil, fmt.Errorf("parse insecure image reference %q: %w", imageRef, err)
	}
	return ref, nil
}

func insecureOCIRegistry(host string) bool {
	for _, registry := range strings.Split(os.Getenv("NAOKI_OCI_INSECURE_REGISTRIES"), ",") {
		if strings.TrimSpace(registry) == host {
			return true
		}
	}
	return false
}

func runOCI(args []string) int {
	ensureDockerConfigHome(currentUserHome)
	return runOCIWithIO(context.Background(), args, os.Stdout, os.Stderr)
}

// ensureDockerConfigHome lets the keychain find ~/.docker/config.json when the
// process has no HOME: nknode runs under systemd, which sets none, and the
// keychain then reads no config at all and pulls anonymously (ECR answers 401).
// The Docker CLI falls back to the user database the same way.
func ensureDockerConfigHome(lookup func() (string, error)) {
	if os.Getenv("DOCKER_CONFIG") != "" || os.Getenv("HOME") != "" {
		return
	}
	if home, err := lookup(); err == nil && home != "" {
		_ = os.Setenv("HOME", home)
	}
}

func currentUserHome() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

func runOCIWithIO(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: nknode oci <config-digest|start-config|export> <image-ref>")
		return 2
	}
	if args[0] != "config-digest" && args[0] != "start-config" && args[0] != "export" {
		fmt.Fprintf(stderr, "unknown oci command %q\n", args[0])
		fmt.Fprintln(stderr, "usage: nknode oci <config-digest|start-config|export> <image-ref>")
		return 2
	}

	cacheDir, cacheMaxBytes := ociCacheConfig()
	var metadataRef name.Digest
	var err error
	if args[0] != "export" {
		var metadata ociImageMetadata
		var foundMetadata bool
		metadataRef, metadata, foundMetadata, err = ociCachedMetadata(cacheDir, args[1])
		if err != nil {
			fmt.Fprintf(stderr, "oci %s: %v\n", args[0], err)
			return 1
		}
		if foundMetadata {
			writeOCIMetadataCommand(stdout, args[0], metadata)
			return 0
		}
	}

	img, err := resolveOCIImage(ctx, args[1])
	if err != nil {
		fmt.Fprintf(stderr, "oci %s: %v\n", args[0], err)
		return 1
	}

	switch args[0] {
	case "config-digest":
		digest, err := img.ConfigName()
		if err != nil {
			fmt.Fprintf(stderr, "oci config-digest: %v\n", err)
			return 1
		}
		config, err := img.ConfigFile()
		if err != nil {
			fmt.Fprintf(stderr, "oci config-digest: %v\n", err)
			return 1
		}
		metadata := ociMetadataFromImage(digest, config.Config)
		writeOCIMetadata(cacheDir, metadataRef, metadata, stderr)
		_, _ = fmt.Fprintln(stdout, metadata.ConfigDigest)
		return 0
	case "start-config":
		config, err := img.ConfigFile()
		if err != nil {
			fmt.Fprintf(stderr, "oci start-config: %v\n", err)
			return 1
		}
		digest, err := img.ConfigName()
		if err != nil {
			fmt.Fprintf(stderr, "oci start-config: %v\n", err)
			return 1
		}
		metadata := ociMetadataFromImage(digest, config.Config)
		writeOCIMetadata(cacheDir, metadataRef, metadata, stderr)
		writeOCIStartConfig(stdout, metadata.startConfig())
		return 0
	case "export":
		keep := map[string]struct{}{}
		if cacheDir != "" {
			var release func()
			img, keep, release, err = cacheOCIImage(img, cacheDir)
			if err != nil {
				fmt.Fprintf(stderr, "oci export: %v\n", err)
				return 1
			}
			defer release()
		}

		tar := mutate.Extract(img)
		if _, err := io.Copy(stdout, tar); err != nil {
			_ = tar.Close()
			fmt.Fprintf(stderr, "oci export: %v\n", err)
			return 1
		}
		if err := tar.Close(); err != nil {
			fmt.Fprintf(stderr, "oci export: %v\n", err)
			return 1
		}
		if cacheDir != "" {
			touchOCILayerLRU(cacheDir, keep)
			if err := enforceOCICacheBudget(cacheDir, cacheMaxBytes, keep); err != nil {
				fmt.Fprintf(stderr, "oci cache eviction: %v\n", err)
			}
		}
		return 0
	}
	return 2
}

func ociCacheConfig() (dir string, maxBytes int64) {
	dir = strings.TrimSpace(os.Getenv("NAOKI_OCI_CACHE_DIR"))
	if dir == "off" {
		return "", 0
	}
	if dir == "" {
		dir = defaultOCICacheDir
	}
	maxBytes = defaultOCICacheMaxBytes
	if value := strings.TrimSpace(os.Getenv("NAOKI_OCI_CACHE_MAX_BYTES")); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil && parsed > 0 {
			maxBytes = parsed
		}
	}
	return dir, maxBytes
}

type ociImageMetadata struct {
	ConfigDigest string   `json:"configDigest"`
	Entrypoint   []string `json:"entrypoint"`
	Cmd          []string `json:"cmd"`
	WorkingDir   string   `json:"workingDir"`
	Env          []string `json:"env"`
}

func ociCachedMetadata(dir, imageRef string) (name.Digest, ociImageMetadata, bool, error) {
	if dir == "" {
		return name.Digest{}, ociImageMetadata{}, false, nil
	}
	ref, err := parseOCIReference(imageRef)
	if err != nil {
		return name.Digest{}, ociImageMetadata{}, false, err
	}
	digest, ok := ref.(name.Digest)
	if !ok {
		return name.Digest{}, ociImageMetadata{}, false, nil
	}
	metadata, found := readOCIMetadata(dir, digest)
	return digest, metadata, found, nil
}

func readOCIMetadata(dir string, ref name.Digest) (ociImageMetadata, bool) {
	contents, err := os.ReadFile(ociMetadataPath(dir, ref))
	if err != nil {
		return ociImageMetadata{}, false
	}
	metadata := ociImageMetadata{}
	if err := json.Unmarshal(contents, &metadata); err != nil {
		return ociImageMetadata{}, false
	}
	if _, err := v1.NewHash(metadata.ConfigDigest); err != nil {
		return ociImageMetadata{}, false
	}
	return metadata, true
}

func ociMetadataFromImage(configDigest v1.Hash, config v1.Config) ociImageMetadata {
	return ociImageMetadata{
		ConfigDigest: configDigest.String(),
		Entrypoint:   config.Entrypoint,
		Cmd:          config.Cmd,
		WorkingDir:   config.WorkingDir,
		Env:          config.Env,
	}
}

func (m ociImageMetadata) startConfig() v1.Config {
	return v1.Config{
		Entrypoint: m.Entrypoint,
		Cmd:        m.Cmd,
		WorkingDir: m.WorkingDir,
		Env:        m.Env,
	}
}

func writeOCIMetadata(dir string, ref name.Digest, metadata ociImageMetadata, stderr io.Writer) {
	if dir == "" || ref.DigestStr() == "" {
		return
	}
	if err := storeOCIMetadata(dir, ref, metadata); err != nil {
		fmt.Fprintf(stderr, "oci metadata cache: %v\n", err)
	}
}

func storeOCIMetadata(dir string, ref name.Digest, metadata ociImageMetadata) error {
	contents, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	metadataDir := filepath.Join(dir, "meta")
	if err := os.MkdirAll(metadataDir, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(metadataDir, ".naoki-oci-meta-*")
	if err != nil {
		return err
	}
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporary.Name())
		return err
	}
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporary.Name())
		return err
	}
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporary.Name())
		return err
	}
	if err := os.Rename(temporary.Name(), ociMetadataPath(dir, ref)); err != nil {
		_ = os.Remove(temporary.Name())
		return err
	}
	return nil
}

func ociMetadataPath(dir string, ref name.Digest) string {
	return filepath.Join(dir, "meta", ref.DigestStr()+"-linux-"+runtime.GOARCH+".json")
}

func writeOCIMetadataCommand(stdout io.Writer, command string, metadata ociImageMetadata) {
	if command == "config-digest" {
		_, _ = fmt.Fprintln(stdout, metadata.ConfigDigest)
		return
	}
	writeOCIStartConfig(stdout, metadata.startConfig())
}

// atomicFilesystemCache uses the standard filesystem cache for reads, but
// writes each layer to a temporary file before an atomic rename. A cache hit
// therefore never observes a half-written layer, and layer locks keep eviction
// from removing a file while another export is using it.
type atomicFilesystemCache struct {
	filesystem cache.Cache
	dir        string
}

func newAtomicFilesystemCache(dir string) *atomicFilesystemCache {
	return &atomicFilesystemCache{
		filesystem: cache.NewFilesystemCache(dir),
		dir:        dir,
	}
}

func (c *atomicFilesystemCache) Get(hash v1.Hash) (v1.Layer, error) {
	return c.filesystem.Get(hash)
}

func (c *atomicFilesystemCache) Put(layer v1.Layer) (v1.Layer, error) {
	digest, err := layer.Digest()
	if err != nil {
		return nil, err
	}
	diffID, err := layer.DiffID()
	if err != nil {
		return nil, err
	}
	return &atomicCachedLayer{
		Layer:  layer,
		cache:  c,
		digest: digest,
		diffID: diffID,
	}, nil
}

func (c *atomicFilesystemCache) Delete(hash v1.Hash) error {
	return c.filesystem.Delete(hash)
}

type atomicCachedLayer struct {
	v1.Layer
	cache          *atomicFilesystemCache
	digest, diffID v1.Hash
}

func (l *atomicCachedLayer) Compressed() (io.ReadCloser, error) {
	return l.cache.cacheReader(l.digest, l.Layer.Compressed, func(layer v1.Layer) (io.ReadCloser, error) {
		return layer.Compressed()
	})
}

func (l *atomicCachedLayer) Uncompressed() (io.ReadCloser, error) {
	return l.cache.cacheReader(l.diffID, l.Layer.Uncompressed, func(layer v1.Layer) (io.ReadCloser, error) {
		return layer.Uncompressed()
	})
}

func (c *atomicFilesystemCache) cacheReader(hash v1.Hash, source func() (io.ReadCloser, error), cached func(v1.Layer) (io.ReadCloser, error)) (io.ReadCloser, error) {
	if layer, err := c.Get(hash); err == nil {
		return cached(layer)
	} else if !errors.Is(err, cache.ErrNotFound) {
		return nil, err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, err
	}
	temporary, err := os.CreateTemp(c.dir, ".naoki-oci-cache-*")
	if err != nil {
		return nil, err
	}
	reader, err := source()
	if err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporary.Name())
		return nil, err
	}
	return &atomicCachingReadCloser{
		reader:    reader,
		temporary: temporary,
		path:      ociCacheFilePath(c.dir, hash.String()),
	}, nil
}

type atomicCachingReadCloser struct {
	reader    io.ReadCloser
	temporary *os.File
	path      string
	finished  bool
}

func (r *atomicCachingReadCloser) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		if _, writeErr := r.temporary.Write(buffer[:n]); writeErr != nil {
			_ = r.discard()
			return n, writeErr
		}
	}
	if err == io.EOF {
		if finishErr := r.finish(); finishErr != nil {
			return n, finishErr
		}
	} else if err != nil {
		_ = r.discard()
	}
	return n, err
}

func (r *atomicCachingReadCloser) Close() error {
	if !r.finished {
		if _, err := io.Copy(r.temporary, r.reader); err != nil {
			_ = r.discard()
			_ = r.reader.Close()
			return err
		}
		if err := r.finish(); err != nil {
			_ = r.reader.Close()
			return err
		}
	}
	return r.reader.Close()
}

func (r *atomicCachingReadCloser) finish() error {
	if r.finished {
		return nil
	}
	r.finished = true
	if err := r.temporary.Close(); err != nil {
		_ = os.Remove(r.temporary.Name())
		return err
	}
	if err := os.Rename(r.temporary.Name(), r.path); err != nil {
		_ = os.Remove(r.temporary.Name())
		return err
	}
	return nil
}

func (r *atomicCachingReadCloser) discard() error {
	if r.finished {
		return nil
	}
	r.finished = true
	if err := r.temporary.Close(); err != nil {
		return err
	}
	return os.Remove(r.temporary.Name())
}

type ociCacheEntry struct {
	path string
	size int64
	used time.Time
}

func cacheOCIImage(img v1.Image, dir string) (v1.Image, map[string]struct{}, func(), error) {
	hashes, err := ociImageLayerHashes(img)
	if err != nil {
		return nil, nil, nil, err
	}
	release, err := lockOCILayers(dir, hashes)
	if err != nil {
		return nil, nil, nil, err
	}
	return cache.Image(img, newAtomicFilesystemCache(dir)), hashes, release, nil
}

func ociImageLayerHashes(img v1.Image) (map[string]struct{}, error) {
	layers, err := img.Layers()
	if err != nil {
		return nil, err
	}
	hashes := make(map[string]struct{}, len(layers)*2)
	for _, layer := range layers {
		digest, err := layer.Digest()
		if err != nil {
			return nil, err
		}
		diffID, err := layer.DiffID()
		if err != nil {
			return nil, err
		}
		hashes[digest.String()] = struct{}{}
		hashes[diffID.String()] = struct{}{}
	}
	return hashes, nil
}

func lockOCILayers(dir string, hashes map[string]struct{}) (func(), error) {
	lockDir := filepath.Join(dir, ".locks")
	if err := os.MkdirAll(lockDir, 0o700); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(hashes))
	for hash := range hashes {
		names = append(names, hash)
	}
	sort.Strings(names)
	locks := make([]*os.File, 0, len(names))
	for _, hash := range names {
		lock, err := os.OpenFile(filepath.Join(lockDir, hash), os.O_CREATE|os.O_RDWR, 0o600)
		if err == nil {
			err = syscall.Flock(int(lock.Fd()), syscall.LOCK_SH)
		}
		if err != nil {
			if lock != nil {
				_ = lock.Close()
			}
			for _, acquired := range locks {
				_ = syscall.Flock(int(acquired.Fd()), syscall.LOCK_UN)
				_ = acquired.Close()
			}
			return nil, err
		}
		locks = append(locks, lock)
	}
	return func() {
		for _, lock := range locks {
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			_ = lock.Close()
		}
	}, nil
}

func touchOCILayerLRU(dir string, hashes map[string]struct{}) {
	now := time.Now()
	for hash := range hashes {
		_ = os.Chtimes(ociCacheFilePath(dir, hash), now, now)
	}
}

func enforceOCICacheBudget(dir string, maxBytes int64, keep map[string]struct{}) error {
	entries, err := listOCICacheEntries(dir)
	if err != nil {
		return err
	}
	var total int64
	for _, entry := range entries {
		total += entry.size
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].used.Before(entries[j].used)
	})
	for _, entry := range entries {
		if total <= maxBytes {
			break
		}
		if _, ok := keep[filepath.Base(entry.path)]; ok {
			continue
		}
		removed, err := removeOCICacheEntry(dir, entry.path)
		if err != nil {
			return err
		}
		if removed {
			total -= entry.size
		}
	}
	return nil
}

func listOCICacheEntries(dir string) ([]ociCacheEntry, error) {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]ociCacheEntry, 0, len(dirEntries))
	for _, entry := range dirEntries {
		if entry.IsDir() || !looksLikeOCICacheDigest(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		entries = append(entries, ociCacheEntry{
			path: filepath.Join(dir, entry.Name()),
			size: info.Size(),
			used: info.ModTime(),
		})
	}
	return entries, nil
}

func looksLikeOCICacheDigest(name string) bool {
	algorithm, hex, found := strings.Cut(name, ":")
	expectedLength := map[string]int{"sha256": 64, "sha512": 128}[algorithm]
	if !found || len(hex) != expectedLength {
		return false
	}
	for _, char := range hex {
		if char < '0' || char > '9' && char < 'a' || char > 'f' {
			return false
		}
	}
	return true
}

func removeOCICacheEntry(dir, path string) (bool, error) {
	lock, err := os.OpenFile(filepath.Join(dir, ".locks", filepath.Base(path)), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return false, nil
		}
		return false, err
	}
	defer func() {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	}()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return false, err
	}
	return true, nil
}

func ociCacheFilePath(dir, hash string) string {
	return filepath.Join(dir, hash)
}

func writeOCIStartConfig(w io.Writer, config v1.Config) {
	for _, entrypoint := range config.Entrypoint {
		_, _ = fmt.Fprintln(w, entrypoint)
	}
	_, _ = fmt.Fprintln(w, "---")
	for _, cmd := range config.Cmd {
		_, _ = fmt.Fprintln(w, cmd)
	}
	_, _ = fmt.Fprintln(w, "---")
	_, _ = fmt.Fprintln(w, config.WorkingDir)
	_, _ = fmt.Fprintln(w, "---")
	for _, entry := range config.Env {
		_, _ = fmt.Fprintln(w, entry)
	}
}
