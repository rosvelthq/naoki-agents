package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// Reservations outlive vmDir and state.json, including failed cleanup. Only a
// completed cleanup releases a UID. The serve lock excludes other daemons;
// jailMu serializes concurrent boots and teardown within this daemon.
var jailMu sync.Mutex
var jailParent string

type jailConfig struct {
	Binary   string
	Base     string
	UIDMin   int
	UIDCount int
}

type vmJail struct {
	ID           string `json:"id"`
	UID          int    `json:"uid"`
	GID          int    `json:"gid"`
	VMDir        string `json:"vmDir"`
	Base         string `json:"base"`
	ExecFile     string `json:"execFile"`
	ParentCgroup string `json:"parentCgroup"`
}

func jailerEnabled() bool {
	v := os.Getenv("NAOKI_FIRECRACKER_JAILER")
	return v == "1" || v == "true"
}

func jailerConfig() (jailConfig, error) {
	c := jailConfig{Binary: "jailer", Base: filepath.Join(dataDir, "jailer"), UIDMin: 200000, UIDCount: 10000}
	if v := os.Getenv("NAOKI_JAILER_BINARY"); v != "" {
		c.Binary = v
	}
	if v := os.Getenv("NAOKI_JAILER_CHROOT_BASE"); v != "" {
		c.Base = v
	}
	for key, dst := range map[string]*int{"NAOKI_JAILER_UID_MIN": &c.UIDMin, "NAOKI_JAILER_UID_COUNT": &c.UIDCount} {
		if v := os.Getenv(key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			*dst = n
		}
	}
	if !filepath.IsAbs(c.Base) || filepath.Clean(c.Base) == "/" {
		return c, fmt.Errorf("jailer chroot base must be an absolute non-root directory")
	}
	if c.UIDMin <= 0 || c.UIDCount <= 0 || c.UIDMin > math.MaxInt32 || c.UIDCount > math.MaxInt32 || int64(c.UIDMin)+int64(c.UIDCount) > math.MaxInt32 {
		return c, fmt.Errorf("invalid jailer UID/GID range")
	}
	c.Base = filepath.Clean(c.Base)
	return c, nil
}

func jailID(vmDir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(vmDir)))
	return fmt.Sprintf("%x", sum[:16])
}
func jailRegistry() string           { return filepath.Join(dataDir, "jailer-state") }
func (j *vmJail) recordPath() string { return filepath.Join(jailRegistry(), j.ID+".json") }
func (j *vmJail) dir() string        { return filepath.Join(j.Base, filepath.Base(j.ExecFile), j.ID) }
func (j *vmJail) root() string       { return filepath.Join(j.dir(), "root") }
func (j *vmJail) cgroup() string     { return filepath.Join("/sys/fs/cgroup", j.ParentCgroup, j.ID) }

func (j *vmJail) validate() error {
	if j.ID != jailID(j.VMDir) || !filepath.IsAbs(j.VMDir) || j.UID <= 0 || j.GID != j.UID ||
		!filepath.IsAbs(j.Base) || filepath.Clean(j.Base) != j.Base || j.Base == "/" ||
		!filepath.IsAbs(j.ExecFile) || !strings.Contains(filepath.Base(j.ExecFile), "firecracker") ||
		!validJailParent(j.ParentCgroup) {
		return fmt.Errorf("invalid jail reservation %q", j.ID)
	}
	return nil
}

func readJailRecord(path string) (*vmJail, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var j vmJail
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, err
	}
	if err := j.validate(); err != nil {
		return nil, err
	}
	if filepath.Base(path) != j.ID+".json" {
		return nil, fmt.Errorf("jail reservation filename mismatch")
	}
	return &j, nil
}

func readVMJail(vmDir string) (*vmJail, error) {
	j, err := readJailRecord(filepath.Join(jailRegistry(), jailID(vmDir)+".json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err == nil && j.VMDir != filepath.Clean(vmDir) {
		return nil, fmt.Errorf("jail ID collision for %s", vmDir)
	}
	return j, err
}

func allJails() ([]*vmJail, error) {
	entries, err := os.ReadDir(jailRegistry())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*vmJail
	for _, ent := range entries {
		if !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		j, err := readJailRecord(filepath.Join(jailRegistry(), ent.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, nil
}

func allocateJailUID(min, count int, existing []*vmJail) (int, error) {
	if min <= 0 || count <= 0 || min > math.MaxInt32 || count > math.MaxInt32 || int64(min)+int64(count) > math.MaxInt32 {
		return 0, fmt.Errorf("invalid UID/GID range")
	}
	used, err := jailUIDs(existing)
	if err != nil {
		return 0, err
	}
	for uid := min; uid < min+count; uid++ {
		if _, ok := used[uid]; !ok {
			return uid, nil
		}
	}
	return 0, fmt.Errorf("jailer UID/GID range exhausted")
}

func jailUIDs(existing []*vmJail) (map[int]string, error) {
	used := map[int]string{}
	for _, j := range existing {
		if j.UID <= 0 || j.GID != j.UID {
			return nil, fmt.Errorf("invalid jail UID/GID")
		}
		if other, ok := used[j.UID]; ok {
			return nil, fmt.Errorf("UID/GID %d collision: %s and %s", j.UID, other, j.ID)
		}
		used[j.UID] = j.ID
	}
	return used, nil
}

func prepareVMJail(vmDir string, vcpu, memMiB int) (*vmJail, jailConfig, error) {
	if !jailerEnabled() {
		return nil, jailConfig{}, nil
	}
	c, err := jailerConfig()
	if err != nil {
		return nil, c, err
	}
	if _, err := jailLimits(vcpu, memMiB); err != nil {
		return nil, c, err
	}
	if _, err := exec.LookPath(c.Binary); err != nil {
		return nil, c, err
	}
	fc, err := exec.LookPath("firecracker")
	if err != nil {
		return nil, c, err
	}
	fc, err = filepath.EvalSymlinks(fc)
	if err != nil {
		return nil, c, err
	}
	if _, err := os.Lstat(vmDir); !os.IsNotExist(err) {
		return nil, c, fmt.Errorf("VM directory already exists or is inaccessible: %s", vmDir)
	}
	if err := os.MkdirAll(c.Base, 0o700); err != nil {
		return nil, c, err
	}
	// The official jailer canonicalizes this path; persist the same root that
	// /proc/<pid>/root will report, including when an operator uses a symlink.
	c.Base, err = filepath.EvalSymlinks(c.Base)
	if err != nil {
		return nil, c, err
	}
	j, err := reserveJail(vmDir, c, fc, jailParent)
	return j, c, err
}

func reserveJail(vmDir string, c jailConfig, execFile, parent string) (*vmJail, error) {
	jailMu.Lock()
	defer jailMu.Unlock()
	existing, err := allJails()
	if err != nil {
		return nil, err
	}
	uid, err := allocateJailUID(c.UIDMin, c.UIDCount, existing)
	if err != nil {
		return nil, err
	}
	j := &vmJail{ID: jailID(vmDir), UID: uid, GID: uid, VMDir: filepath.Clean(vmDir), Base: c.Base, ExecFile: execFile, ParentCgroup: parent}
	if err := j.validate(); err != nil {
		return nil, err
	}
	for _, old := range existing {
		if old.ID == j.ID {
			return nil, fmt.Errorf("jail already reserved: %s", j.ID)
		}
	}
	if _, err := os.Lstat(j.dir()); !os.IsNotExist(err) {
		return nil, fmt.Errorf("jail directory already exists or is inaccessible: %s", j.dir())
	}
	if err := os.MkdirAll(jailRegistry(), 0o700); err != nil {
		return nil, err
	}
	// Atomic publication: a crash before rename leaves no resources to clean.
	if err := writeJSONFile(j.recordPath()+".tmp", j); err != nil {
		return nil, err
	}
	if err := os.Rename(j.recordPath()+".tmp", j.recordPath()); err != nil {
		return nil, err
	}
	return j, nil
}

func jailLimits(vcpu, memMiB int) ([]string, error) {
	// Guest RAM is not the VMM's entire RSS. Allow 25% (at least 128 MiB)
	// for VMM overhead and charged disk cache, but no swapping guest memory.
	if vcpu <= 0 || vcpu > 32 || memMiB <= 0 || int64(memMiB) > (math.MaxInt64>>20)*4/5-128 {
		return nil, fmt.Errorf("invalid jail CPU/memory request")
	}
	overhead := max(memMiB/4, 128)
	return []string{
		fmt.Sprintf("cpu.max=%d 100000", int64(vcpu)*100000),
		fmt.Sprintf("memory.max=%d", (int64(memMiB)+int64(overhead))<<20),
		"memory.swap.max=0",
	}, nil
}

func jailArgs(j *vmJail, vcpu, memMiB int) ([]string, error) {
	limits, err := jailLimits(vcpu, memMiB)
	if err != nil {
		return nil, err
	}
	args := []string{"--id", j.ID, "--exec-file", j.ExecFile, "--uid", strconv.Itoa(j.UID), "--gid", strconv.Itoa(j.GID), "--chroot-base-dir", j.Base, "--cgroup-version", "2", "--parent-cgroup", j.ParentCgroup}
	for _, limit := range limits {
		args = append(args, "--cgroup", limit)
	}
	return append(args, "--", "--api-sock", "/run/firecracker.sock", "--config-file", "/resources/config.json"), nil
}

func inJailResource(vmDir, hostPath string, readOnly ...string) (string, error) {
	if slices.Contains(readOnly, hostPath) {
		return "/resources/lower.ext4", nil
	}
	if hostPath == initramfsPath() {
		return "/resources/initramfs.cpio", nil
	}
	if hostPath == filepath.Join(dataDir, "vmlinux") {
		return "/resources/vmlinux", nil
	}
	rel, err := filepath.Rel(vmDir, hostPath)
	if err != nil || filepath.Dir(rel) != "." || rel == "." || rel == ".." {
		return "", fmt.Errorf("resource outside VM directory: %s", hostPath)
	}
	if rel != "rootfs.ext4" && rel != "upper.ext4" && rel != "config.json" && !(strings.HasPrefix(rel, "ephemeral-") && strings.HasSuffix(rel, ".ext4")) {
		return "", fmt.Errorf("unexpected jail resource: %s", rel)
	}
	return "/resources/" + rel, nil
}

func translateJailConfig(cfg map[string]any, vmDir string, readOnly ...string) error {
	boot := cfg["boot-source"].(map[string]any)
	kernel, err := inJailResource(vmDir, boot["kernel_image_path"].(string))
	if err != nil {
		return err
	}
	boot["kernel_image_path"] = kernel
	if initrd, ok := boot["initrd_path"].(string); ok {
		inside, err := inJailResource(vmDir, initrd)
		if err != nil {
			return err
		}
		boot["initrd_path"] = inside
	}
	for _, item := range cfg["drives"].([]any) {
		drive := item.(map[string]any)
		hostPath := drive["path_on_host"].(string)
		if slices.Contains(readOnly, hostPath) && drive["is_read_only"] != true {
			return fmt.Errorf("shared photo must be a read-only drive")
		}
		path, err := inJailResource(vmDir, hostPath, readOnly...)
		if err != nil {
			return err
		}
		drive["path_on_host"] = path
	}
	if device, ok := cfg["vsock"].(map[string]any); ok {
		if device["uds_path"] != vmVsockPath(vmDir) {
			return fmt.Errorf("unexpected vsock path: %v", device["uds_path"])
		}
		device["uds_path"] = jailVsockPath
	}
	return nil
}

func stageJail(j *vmJail, resources []string, readOnly ...string) error {
	if err := os.MkdirAll(filepath.Dir(j.dir()), 0o700); err != nil {
		return err
	}
	// Never reuse an old jail tree, even if its reservation was lost.
	if err := os.Mkdir(j.dir(), 0o700); err != nil {
		return err
	}
	resourceDir := filepath.Join(j.root(), "resources")
	if err := os.MkdirAll(resourceDir, 0o755); err != nil {
		return err
	}
	runDir := filepath.Join(j.root(), "run")
	if err := os.Mkdir(runDir, 0o700); err != nil {
		return err
	}
	if err := os.Chown(runDir, j.UID, j.GID); err != nil {
		return err
	}
	// The jailed VMM creates the socket in its UID-owned run directory. The
	// host always addresses it through the same per-VM path, also after restart.
	if err := os.Symlink(filepath.Join(j.root(), jailVsockPath), vmVsockPath(j.VMDir)); err != nil {
		return err
	}
	for _, src := range resources {
		inside, err := inJailResource(j.VMDir, src, readOnly...)
		if err != nil {
			return err
		}
		info, err := os.Lstat(src)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("jail resource is not regular: %s", src)
		}
		dst := filepath.Join(j.root(), inside)
		if err := os.Link(src, dst); err != nil {
			return fmt.Errorf("hard link jail resource (same filesystem required): %w", err)
		}
		if strings.HasSuffix(src, ".ext4") && src != initramfsPath() && !slices.Contains(readOnly, src) {
			if err := os.Chown(dst, j.UID, j.GID); err != nil {
				return err
			}
			if err := os.Chmod(dst, 0o600); err != nil {
				return err
			}
		} else {
			// Never chown/chmod shared kernel, initramfs or verify photo inodes.
			if !readOnlyJailResource(info) {
				return fmt.Errorf("read-only jail resource must be root-owned and world-readable: %s", src)
			}
		}
	}
	return nil
}

func startJailedFirecracker(j *vmJail, binary string, vcpu, memMiB int, console *guestConsole) (*watchedVMM, error) {
	args, err := jailArgs(j, vcpu, memMiB)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(binary, args...)
	// No daemonize/new-pid-ns: exec preserves the PID used by stop/adoption.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return startCapturedVMM(cmd, console)
}

func cleanupJail(j *vmJail) {
	if j == nil {
		return
	}
	jailMu.Lock()
	defer jailMu.Unlock()
	if err := removeJail(j); err != nil {
		log.Printf("cleanup jail %s (UID remains reserved): %v", j.ID, err)
	}
}

func removeJail(j *vmJail) error {
	if err := j.validate(); err != nil {
		return err
	}
	// A populated cgroup cannot be removed. Never release the UID or unlink a
	// running VM's disks if a kill failed or adoption could not identify it.
	if err := removeJailCgroup(j.cgroup()); err != nil {
		return err
	}
	if err := os.RemoveAll(j.dir()); err != nil {
		return err
	}
	if err := os.Remove(j.recordPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func readOnlyJailResource(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && info.Mode().Perm()&0022 == 0 && info.Mode().Perm()&0004 != 0
}
