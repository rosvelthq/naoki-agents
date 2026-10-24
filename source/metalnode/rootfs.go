package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultTemplateMaxCount = 8
	defaultTemplateMaxBytes = 32 << 30 // 32 GiB
)

// templateRootfsPath is the pristine, shared cache object for an OCI image.
// Pods must never mount this path; boot clones a per-VM disk from it.
func templateRootfsPath(image string) string {
	name := templateBaseName(image)
	if diskHelperEnabled() {
		name += "-helper"
	}
	return filepath.Join(templatesDir(), name+".ext4")
}

func templatesDir() string {
	return filepath.Join(dataDir, "rootfs", "templates")
}

func templateBaseName(image string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(image)))
	return fmt.Sprintf("image-%x", sum[:16])
}

var templateBuildLocks sync.Map
var templateUsers = struct {
	sync.Mutex
	paths map[string]int
}{paths: make(map[string]int)}

// Call retain while holding templateLock (or during startup readoption before
// admission). References survive cloning and are released when the VM stops.
func retainTemplate(path string) {
	if path == "" {
		return
	}
	templateUsers.Lock()
	defer templateUsers.Unlock()
	templateUsers.paths[filepath.Clean(path)]++
}

func releaseTemplate(path string) {
	if path == "" {
		return
	}
	templateUsers.Lock()
	defer templateUsers.Unlock()
	path = filepath.Clean(path)
	if templateUsers.paths[path] <= 1 {
		delete(templateUsers.paths, path)
	} else {
		templateUsers.paths[path]--
	}
}

func templateInUse(path string) bool {
	templateUsers.Lock()
	defer templateUsers.Unlock()
	return templateUsers.paths[filepath.Clean(path)] > 0
}

// templateLock guards a template file. Building, importing, publishing and
// evicting it take the write lock; cloning only reads it and takes the read
// lock, so concurrent boots from one template no longer queue behind each other.
func templateLock(template string) *sync.RWMutex {
	lockValue, _ := templateBuildLocks.LoadOrStore(filepath.Clean(template), &sync.RWMutex{})
	return lockValue.(*sync.RWMutex)
}

// withTemplateRootfs builds (or reuses) the template for image and runs use on it
// while still holding the template lock: a rebuild rewrites the file in place and
// eviction deletes it, so neither may run while a boot is cloning it.
func withTemplateRootfs(ctx context.Context, scripts, image, nkpodBin string, use func(template string) error) error {
	template := templateRootfsPath(image)
	lock := templateLock(template)
	lockDone := startPhase(ctx, "template-lock-wait")
	lock.Lock()
	lockDone()
	pullDone := startPhase(ctx, "template-resolve-pull")
	err := buildTemplateRootfs(ctx, scripts, image, template, nkpodBin)
	pullDone()
	if err == nil {
		touchTemplateLRU(template)
		err = use(template)
	}
	lock.Unlock()
	if err != nil {
		return err
	}
	if err := enforceTemplateCacheBudget(template); err != nil {
		// Budget enforcement must not fail the boot; log via stderr from caller if needed.
		fmt.Fprintf(os.Stderr, "template cache eviction: %v\n", err)
	}
	return nil
}

func buildTemplateRootfs(ctx context.Context, scripts, image, template, nkpodBin string) error {
	if err := os.MkdirAll(filepath.Dir(template), 0o755); err != nil {
		return err
	}
	if diskHelperEnabled() {
		return diskBuildTemplate(ctx, image, template)
	}
	nknodeBin, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find nknode binary: %w", err)
	}
	mountBin := filepath.Join(filepath.Dir(nkpodBin), "naoki-mount-ext4")
	args := []string{image, template, nkpodBin}
	if _, err := os.Stat(mountBin); err == nil {
		args = append(args, mountBin)
	}
	if err := runScriptWithEnv(ctx, filepath.Join(scripts, "build-rootfs-from-oci.sh"), []string{"NAOKI_NKNODE_BIN=" + nknodeBin}, args...); err != nil {
		return fmt.Errorf("rootfs template: %w", err)
	}
	return nil
}

func touchTemplateLRU(template string) {
	now := time.Now()
	_ = os.Chtimes(template, now, now)
	stamp := strings.TrimSuffix(template, ".ext4") + ".stamp"
	if _, err := os.Stat(stamp); err == nil {
		_ = os.Chtimes(stamp, now, now)
	}
}

type templateEntry struct {
	path  string
	size  int64
	atime time.Time
}

func templateCacheLimits() (maxCount int, maxBytes int64) {
	maxCount = defaultTemplateMaxCount
	maxBytes = int64(defaultTemplateMaxBytes)
	if v := strings.TrimSpace(os.Getenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxCount = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("NAOKI_ROOTFS_TEMPLATE_MAX_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			maxBytes = n
		}
	}
	return maxCount, maxBytes
}

// enforceTemplateCacheBudget deletes least-recently-used templates until under
// count and byte budgets. keep is never deleted (the template just used).
func enforceTemplateCacheBudget(keep string) error {
	maxCount, maxBytes := templateCacheLimits()
	entries, err := listTemplateEntries(templatesDir())
	if err != nil {
		return err
	}
	keep = filepath.Clean(keep)

	var total int64
	for _, e := range entries {
		total += e.size
	}

	// LRU first: oldest atime first.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].atime.Before(entries[j].atime)
	})

	for len(entries) > maxCount || total > maxBytes {
		victims := entries
		progress := false
		for len(victims) > 0 && (len(entries) > maxCount || total > maxBytes) {
			v := victims[0]
			victims = victims[1:]
			if filepath.Clean(v.path) == keep {
				continue
			}
			// A template another boot is building or cloning is in use: skip it.
			victimLock := templateLock(v.path)
			if !victimLock.TryLock() {
				continue
			}
			if templateInUse(v.path) {
				victimLock.Unlock()
				continue
			}
			err := removeTemplateArtifacts(v.path)
			victimLock.Unlock()
			if err != nil {
				return err
			}
			total -= v.size
			entries = filterOut(entries, v.path)
			progress = true
			break
		}
		if !progress {
			break // only keep remains and still over budget
		}
	}
	return nil
}

func listTemplateEntries(dir string) ([]templateEntry, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "*.ext4"))
	if err != nil {
		return nil, err
	}
	guestMatches, err := filepath.Glob(filepath.Join(dir, "guest-import-*", "*", "*", "rootfs.ext4"))
	if err != nil {
		return nil, err
	}
	matches = append(matches, guestMatches...)
	out := make([]templateEntry, 0, len(matches))
	for _, path := range matches {
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		size := fi.Size()
		if filepath.Base(path) == "rootfs.ext4" && filepath.Dir(path) != dir {
			allocated, err := allocatedFileBytes(path)
			if err != nil {
				return nil, err
			}
			size = int64(allocated)
		}
		out = append(out, templateEntry{
			path:  path,
			size:  size,
			atime: fi.ModTime(), // chtimes updates mtime on hit
		})
	}
	return out, nil
}

func filterOut(in []templateEntry, path string) []templateEntry {
	path = filepath.Clean(path)
	out := in[:0]
	for _, e := range in {
		if filepath.Clean(e.path) != path {
			out = append(out, e)
		}
	}
	return out
}

func removeTemplateArtifacts(ext4Path string) error {
	if filepath.Base(ext4Path) == "rootfs.ext4" && strings.HasPrefix(filepath.Clean(ext4Path), filepath.Join(templatesDir(), "guest-import-")) {
		return os.RemoveAll(filepath.Dir(ext4Path))
	}
	base := strings.TrimSuffix(ext4Path, ".ext4")
	for _, p := range []string{ext4Path, ext4Path + ".oci.json", base + ".stamp", base + ".work"} {
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	// Legacy stamp/work next to rootfs/ (pre-templates/ layout).
	name := filepath.Base(base)
	legacy := filepath.Join(dataDir, "rootfs")
	for _, p := range []string{
		filepath.Join(legacy, name+".stamp"),
		filepath.Join(legacy, name+".work"),
		filepath.Join(legacy, name+".ext4"),
	} {
		_ = os.RemoveAll(p)
	}
	return nil
}

const umountAttempts = 5

var (
	umountCmd = func(path string) ([]byte, error) {
		return boundedCombinedOutput(diskCommand("umount", path))
	}
	umountBackoff = 200 * time.Millisecond
)

// unmountWithRetry retries an unmount that fails with "target is busy" (udev or
// blkid probing the loop device right after a write). It never detaches lazily:
// the disk is handed to Firecracker next, and a lingering host mount corrupts it.
// The rootfs: event=... lines are the node's only metrics for this path.
func unmountWithRetry(path string) error {
	var out []byte
	var err error
	for attempt := 1; attempt <= umountAttempts; attempt++ {
		if out, err = umountCmd(path); err == nil {
			if attempt > 1 {
				log.Printf("rootfs: event=umount_retry attempts=%d path=%s", attempt, path)
			}
			return nil
		}
		if attempt < umountAttempts {
			time.Sleep(time.Duration(attempt) * umountBackoff)
		}
	}
	detail := strings.TrimSpace(string(out))
	log.Printf("rootfs: event=umount_failed attempts=%d path=%s: %v: %s", umountAttempts, path, err, detail)
	return fmt.Errorf("umount %s: %w: %s", path, err, detail)
}

// cloneRootfsForVM copies the pristine template into a writable per-VM disk.
// Prefers cp --reflink=auto (COW on supporting FS; full copy otherwise).
// Falls back to a Go copy when cp lacks those flags (e.g. busybox).
func cloneRootfsForVM(template, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	// Guest disks can contain boot variables. Create privately before copying,
	// including during fallback, and only install a complete clone.
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".rootfs-clone-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	cmd := diskCommand("cp", "--reflink=auto", "--sparse=always", template, tmp.Name())
	if out, err := boundedCombinedOutput(cmd); err != nil {
		if err2 := copyFile(template, tmp.Name()); err2 != nil {
			return fmt.Errorf("clone rootfs: cp: %w: %s; fallback: %v", err, strings.TrimSpace(string(out)), err2)
		}
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// growRootfs expands an offline ext4 disk to at least sizeMB (sparse-friendly).
func growRootfs(path string, sizeMB int) error {
	if diskHelperEnabled() {
		return diskPrepareRootfs(context.Background(), path, sizeMB)
	}
	if sizeMB <= 0 {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	want := int64(sizeMB) * 1024 * 1024
	if fi.Size() >= want {
		return nil
	}
	if err := os.Truncate(path, want); err != nil {
		return fmt.Errorf("truncate: %w", err)
	}
	// Offline resize; e2fsck -f required by resize2fs after truncate growth.
	if out, err := boundedCombinedOutput(diskCommand("e2fsck", "-y", "-f", path)); err != nil {
		// e2fsck returns 1 when it fixed errors; still OK to resize.
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() > 1 {
			return fmt.Errorf("e2fsck: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	if out, err := boundedCombinedOutput(diskCommand("resize2fs", path)); err != nil {
		return fmt.Errorf("resize2fs: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		_ = os.Remove(dest)
		return err
	}
	return out.Close()
}

// Compatibility for completed builds made before H2. This runs ONLY on the
// legacy (H3 OFF) host pipeline and ONLY on a verification clone after restart.
// ON always performs the upgrade inside the disposable helper instead.
func upgradeLegacyBuildAgent(path, nkpodBin string) (err error) {
	if diskHelperEnabled() {
		return fmt.Errorf("host agent upgrade forbidden with disk helper enabled")
	}
	agent, err := os.ReadFile(nkpodBin)
	if err != nil {
		return err
	}
	mnt, err := os.MkdirTemp("", "naoki-agent-upgrade-*")
	if err != nil {
		return err
	}
	if out, mountErr := boundedCombinedOutput(diskCommand("mount", "-t", "ext4", "-o", "nodev,nosuid,noexec", path, mnt)); mountErr != nil {
		_ = os.Remove(mnt)
		return fmt.Errorf("mount verification disk: %w: %s", mountErr, out)
	}
	defer func() {
		if unmountErr := unmountWithRetry(mnt); unmountErr != nil {
			err = unmountErr
			return
		}
		_ = os.Remove(mnt)
	}()
	root, err := os.OpenRoot(mnt)
	if err != nil {
		return err
	}
	defer root.Close()
	return replaceRootFile(root, "usr/local/bin/nkpod", agent, 0o755)
}
