package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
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
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"naokiagents/services/ecosystem"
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

func runOCIBuild(args []string) int {
	return runOCIBuildWithIO(args, os.Stdin, os.Stdout, os.Stderr)
}

func runOCIBuildWithIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("oci-build", flag.ContinueOnError)
	flags.SetOutput(stderr)
	cmdJSON := flags.String("cmd", `["/bin/bash"]`, "JSON array for image Config.Cmd")
	out := flags.String("out", "", "output OCI layout directory")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "usage: nknode oci-build --out <layout-dir> [--cmd <json-array>]")
		return 2
	}
	var cmd []string
	if err := json.Unmarshal([]byte(*cmdJSON), &cmd); err != nil {
		fmt.Fprintf(stderr, "oci-build: parse --cmd: %v\n", err)
		return 2
	}
	if cmd == nil {
		fmt.Fprintln(stderr, "oci-build: --cmd must be a JSON array")
		return 2
	}
	digest, err := buildOCIImage(stdin, *out, cmd)
	if err != nil {
		fmt.Fprintf(stderr, "oci-build: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, digest)
	return 0
}

func buildOCIImage(rootfsTar io.Reader, out string, cmd []string) (v1.Hash, error) {
	temporary, err := os.CreateTemp("", "naoki-oci-layer-*.tar")
	if err != nil {
		return v1.Hash{}, fmt.Errorf("create layer buffer: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if _, err := io.Copy(temporary, rootfsTar); err != nil {
		_ = temporary.Close()
		return v1.Hash{}, fmt.Errorf("buffer rootfs layer: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return v1.Hash{}, fmt.Errorf("close rootfs layer: %w", err)
	}

	layer, err := tarball.LayerFromFile(temporaryPath)
	if err != nil {
		return v1.Hash{}, fmt.Errorf("read rootfs layer: %w", err)
	}
	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		return v1.Hash{}, fmt.Errorf("append rootfs layer: %w", err)
	}
	config, err := img.ConfigFile()
	if err != nil {
		return v1.Hash{}, fmt.Errorf("read image config: %w", err)
	}
	config = config.DeepCopy()
	config.OS = "linux"
	config.Architecture = runtime.GOARCH
	config.Config.Cmd = append([]string(nil), cmd...)
	img, err = mutate.ConfigFile(img, config)
	if err != nil {
		return v1.Hash{}, fmt.Errorf("set image config: %w", err)
	}

	layoutPath, err := layout.Write(out, empty.Index)
	if err != nil {
		return v1.Hash{}, fmt.Errorf("create OCI layout: %w", err)
	}
	if err := layoutPath.AppendImage(img, layout.WithPlatform(v1.Platform{OS: "linux", Architecture: runtime.GOARCH})); err != nil {
		return v1.Hash{}, fmt.Errorf("write OCI image: %w", err)
	}
	digest, err := img.ConfigName()
	if err != nil {
		return v1.Hash{}, fmt.Errorf("image config digest: %w", err)
	}
	return digest, nil
}

func runOCIPush(args []string) int {
	return runOCIPushWithIO(context.Background(), args, os.Stdout, os.Stderr)
}

func runOCIPushWithIO(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("oci-push", flag.ContinueOnError)
	flags.SetOutput(stderr)
	layoutDir := flags.String("layout", "", "source OCI layout directory")
	dest := flags.String("dest", "", "destination registry reference")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*layoutDir) == "" || strings.TrimSpace(*dest) == "" {
		fmt.Fprintln(stderr, "usage: nknode oci-push --layout <layout-dir> --dest <registry-ref>")
		return 2
	}
	digest, err := pushOCIImage(ctx, *layoutDir, *dest)
	if err != nil {
		fmt.Fprintf(stderr, "oci-push: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, digest)
	return 0
}

func pushOCIImage(ctx context.Context, layoutDir, dest string) (v1.Hash, error) {
	ensureDockerConfigHome(currentUserHome)
	img, err := singleOCILayoutImage(layoutDir)
	if err != nil {
		return v1.Hash{}, err
	}
	ref, err := parseOCIReference(dest)
	if err != nil {
		return v1.Hash{}, err
	}
	if err := remote.Write(ref, img,
		remote.WithContext(ctx),
		remote.WithAuthFromKeychain(authn.DefaultKeychain),
	); err != nil {
		return v1.Hash{}, fmt.Errorf("push image %q: %w", dest, err)
	}
	digest, err := img.Digest()
	if err != nil {
		return v1.Hash{}, fmt.Errorf("image manifest digest: %w", err)
	}
	return digest, nil
}

func singleOCILayoutImage(dir string) (v1.Image, error) {
	layoutPath, err := layout.FromPath(dir)
	if err != nil {
		return nil, fmt.Errorf("open OCI layout: %w", err)
	}
	index, err := layoutPath.ImageIndex()
	if err != nil {
		return nil, fmt.Errorf("read OCI layout index: %w", err)
	}
	manifest, err := index.IndexManifest()
	if err != nil {
		return nil, fmt.Errorf("read OCI layout manifest: %w", err)
	}
	if len(manifest.Manifests) != 1 {
		return nil, fmt.Errorf("OCI layout contains %d images, want 1", len(manifest.Manifests))
	}
	img, err := index.Image(manifest.Manifests[0].Digest)
	if err != nil {
		return nil, fmt.Errorf("read OCI layout image: %w", err)
	}
	return img, nil
}

func runOCIWithIO(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: nknode oci <config-digest|start-config|export> <image-ref>")
		return 2
	}
	if args[0] != "config-digest" && args[0] != "start-config" && args[0] != "start-spec" && args[0] != "export" {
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
	case "start-config", "start-spec":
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
		writeOCIMetadataCommand(stdout, args[0], metadata)
		return 0
	case "export":
		if cacheDir == "" {
			cacheDir, err = os.MkdirTemp("", "naoki-oci-verified-*")
			if err != nil {
				fmt.Fprintf(stderr, "oci export: %v\n", err)
				return 1
			}
			defer os.RemoveAll(cacheDir)
		}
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
	if command == "start-spec" {
		_ = json.NewEncoder(stdout).Encode(metadata)
		return
	}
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
	f, err := os.Open(ociCacheFilePath(c.dir, hash.String()))
	if os.IsNotExist(err) {
		return nil, cache.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := verifyLayerBytes(f, io.Discard, hash); err != nil {
		return nil, err
	}
	layer, err := c.filesystem.Get(hash)
	if err != nil {
		return nil, err
	}
	return &verifiedCachedLayer{Layer: layer, key: hash}, nil
}

// The cache shares one namespace for compressed digests and DiffIDs. Verifying
// the raw file is insufficient if a caller asks to consume it in the other form.
type verifiedCachedLayer struct {
	v1.Layer
	key v1.Hash
}

func (l *verifiedCachedLayer) Compressed() (io.ReadCloser, error) {
	digest, err := l.Layer.Digest()
	if err != nil {
		return nil, err
	}
	if digest != l.key {
		return nil, fmt.Errorf("cached compressed digest mismatch for %s", l.key)
	}
	return l.Layer.Compressed()
}

func (l *verifiedCachedLayer) Uncompressed() (io.ReadCloser, error) {
	diffID, err := l.Layer.DiffID()
	if err != nil {
		return nil, err
	}
	if diffID != l.key {
		return nil, fmt.Errorf("cached DiffID mismatch for %s", l.key)
	}
	return l.Layer.Uncompressed()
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
	defer reader.Close()
	defer os.Remove(temporary.Name())
	defer temporary.Close()
	// Verify the complete stream before exposing any bytes to extraction.
	if err := verifyLayerBytes(reader, temporary, hash); err != nil {
		return nil, err
	}
	if err := temporary.Close(); err != nil {
		return nil, err
	}
	path := ociCacheFilePath(c.dir, hash.String())
	if err := os.Rename(temporary.Name(), path); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// A single layer cannot consume the entire default shared-cache budget.
const maxOCILayerBytes int64 = 8 << 30

func verifyLayerBytes(src io.Reader, dst io.Writer, expected v1.Hash) error {
	h, err := v1.Hasher(expected.Algorithm)
	if err != nil {
		return err
	}
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, maxOCILayerBytes+1))
	if err != nil {
		return err
	}
	if n > maxOCILayerBytes {
		return errors.New("OCI layer exceeds byte limit")
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != expected.Hex {
		return fmt.Errorf("OCI layer digest mismatch for %s", expected)
	}
	return nil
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

// Update only the small OCI config; build-time environment values never enter it.
func applyBuiltStartSpec(dir string, spec ecosystem.OCIStartSpec) (string, error) {
	img, err := singleOCILayoutImage(dir)
	if err != nil {
		return "", err
	}
	config, err := img.ConfigFile()
	if err != nil {
		return "", err
	}
	config = config.DeepCopy()
	config.Config.Entrypoint = spec.Entrypoint
	config.Config.Cmd = spec.Cmd
	config.Config.WorkingDir = spec.WorkingDir
	config.Config.Env = append([]string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}, spec.Env...)
	img, err = mutate.ConfigFile(img, config)
	if err != nil {
		return "", err
	}
	index := mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: img})
	if _, err := layout.Write(dir, index); err != nil {
		return "", err
	}
	digest, err := img.ConfigName()
	if err != nil {
		return "", err
	}
	return digest.String(), nil
}
