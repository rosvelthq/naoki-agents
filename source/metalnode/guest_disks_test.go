package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

func TestGuestDisksFlagAndBootSource(t *testing.T) {
	for _, flag := range []string{"", "0", "true", "1"} {
		t.Setenv("NAOKI_GUEST_DISKS", flag)
		want := legacyDisksBackend
		if flag == "1" {
			want = guestDisksBackend
		}
		if selectedDiskBackend() != want {
			t.Fatal(flag)
		}
		boot, err := bootSource(want, "/kernel", "/initrd", "10.57.1.2", "10.57.1.1", []ecosystem.WireMount{{Path: "/workspace"}})
		if err != nil {
			t.Fatal(err)
		}
		drive := bootRootDrive(want, "/root.ext4")
		if !reflect.DeepEqual(drive, map[string]any{"drive_id": "rootfs", "path_on_host": "/root.ext4", "is_root_device": flag != "1", "is_read_only": false}) {
			t.Fatal(drive)
		}
		args := boot["boot_args"].(string)
		prefix := ""
		if runtime.GOARCH == "arm64" {
			prefix = "keep_bootcon "
		}
		if flag != "1" {
			if args != prefix+"console=ttyS0 reboot=k panic=1 pci=off systemd.unified_cgroup_hierarchy=0 init=/sbin/init ip=10.57.1.2::10.57.1.1:255.255.255.0" || len(boot) != 2 {
				t.Fatal(boot)
			}
		} else {
			if !strings.Contains(args, " quiet ") || strings.Contains(args, "keep_bootcon") || boot["initrd_path"] != "/initrd" || strings.Contains(args, " init=") || strings.Contains(args, " root=") || !strings.Contains(args, " naoki.mode=boot ") {
				t.Fatal(boot)
			}
			_, encoded, ok := strings.Cut(args, "naoki.disks=")
			if !ok {
				t.Fatal(args)
			}
			disks, err := ecosystem.ParseBootDisks(encoded)
			if err != nil || !reflect.DeepEqual(disks, []ecosystem.BootDisk{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/workspace", New: true}}) {
				t.Fatal(disks, err)
			}
		}
	}
}

func TestGuestBootReadinessAndSpecRouting(t *testing.T) {
	for _, identity := range []string{"ok", `{"init":"guest-disks/old"}`, `{"init":"guest-disks/1"}`} {
		calls := []string{}
		fakeBootControl(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.URL.Path)
			if r.URL.Path == "/healthz" {
				fmt.Fprint(w, identity)
				return
			}
			if r.URL.Path != "/boot-spec" {
				t.Errorf("wrong endpoint: %s", r.URL.Path)
			}
			var spec ecosystem.BootSpec
			if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
				t.Error(err)
			}
			if spec.Env["TEST"] != "value" || !reflect.DeepEqual(spec.OCI.Cmd, []string{"/app"}) {
				t.Error(spec)
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		err := waitNkpodWithBootEnv(ctx, &vm{diskBackend: guestDisksBackend, ociSpec: ecosystem.OCIStartSpec{Cmd: []string{"/app"}}}, map[string]string{"TEST": "value"})
		cancel()
		if identity == `{"init":"guest-disks/1"}` {
			if err != nil || !reflect.DeepEqual(calls, []string{"/healthz", "/boot-spec"}) {
				t.Fatal(calls, err)
			}
		} else if err == nil || len(calls) == 0 || slices.Contains(calls, "/boot-spec") {
			// Readiness keeps polling an untrusted guest; it must never get the spec.
			t.Fatal("untrusted guest accepted", calls, err)
		}
	}
}

func TestGuestBootArtifactsPinnedOnce(t *testing.T) {
	kernel, initrd := filepath.Join(t.TempDir(), "kernel"), filepath.Join(t.TempDir(), "initrd")
	writeTestFile(t, kernel, "kernel", 0444)
	writeTestFile(t, initrd, "initrd", 0444)
	pin := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	for _, pins := range [][2]string{{"", ""}, {pin("kernel"), pin("wrong")}, {pin("wrong"), pin("initrd")}} {
		verifier := &verifiedBootArtifacts{}
		if err := verifier.verify(kernel, initrd, pins[0], pins[1]); err == nil {
			t.Fatal("missing or incorrect pin accepted")
		}
	}
	verifier := &verifiedBootArtifacts{}
	if err := verifier.verify(kernel, initrd, pin("kernel"), pin("initrd")); err != nil {
		t.Fatal(err)
	}
	if err := verifier.verify(kernel, initrd, pin("kernel"), pin("initrd")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(initrd); err != nil {
		t.Fatal(err)
	}
	if err := verifier.verify(kernel, initrd, pin("kernel"), pin("initrd")); err == nil {
		t.Fatal("cached verification accepted replaced artifact")
	}
}

func TestGuestDiskFileOperations(t *testing.T) {
	disk := filepath.Join(t.TempDir(), "work.ext4")
	if err := createGuestWorkDisk(disk, 64); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(disk)
	if info.Size() != 64<<20 || info.Mode().Perm() != 0600 {
		t.Fatal(info)
	}
	if err := createGuestWorkDisk(disk, 128); err == nil {
		t.Fatal("existing disk overwritten")
	}
	if err := createGuestWorkDisk(filepath.Join(t.TempDir(), "tiny"), 63); err == nil {
		t.Fatal("undersized disk accepted")
	}
	old := diskToolCommand
	t.Cleanup(func() { diskToolCommand = old })
	diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/usr/bin/false")
	}
	dest := filepath.Join(t.TempDir(), "root.ext4")
	if err := cloneGuestRootfs(disk, dest, 128); err == nil {
		t.Fatal("dense fallback accepted")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("failed clone installed")
	}
}

// Run the real VM boot through Firecracker launch and the readiness boundary.
// Network/Firecracker are the existing PATH fakes, resource admission uses the
// existing fake host. A deliberately invalid ext4 proves no superblock read.
func TestGuestDisksBootExecGuard(t *testing.T) {
	oldShareable := verifyPhotoShareable
	t.Cleanup(func() { verifyPhotoShareable = oldShareable })
	verifyPhotoShareable = func(info os.FileInfo) bool { return info.Mode().Perm() == 0o644 }
	for _, mode := range []string{"env", "build", "verify"} {
		t.Run(mode, func(t *testing.T) {
			overlay := mode == "verify"
			isolateLimits(t)
			t.Setenv("NAOKI_GUEST_DISKS", "1")
			t.Setenv("NAOKI_DISK_HELPER", "1")
			t.Setenv("NAOKI_FIRECRACKER_JAILER", "")
			t.Setenv("NAOKI_METALNODE_DISABLE_POD_EGRESS", "1")
			t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "1")
			t.Setenv("NAOKI_INITRAMFS", filepath.Join(dataDir, "init.cpio"))
			for path, contents := range map[string]string{filepath.Join(dataDir, "vmlinux"): "kernel", initramfsPath(): "initrd"} {
				writeTestFile(t, path, contents, 0444)
			}
			t.Setenv("NAOKI_KERNEL_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte("kernel"))))
			t.Setenv("NAOKI_INITRAMFS_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte("initrd"))))
			bootArtifacts = verifiedBootArtifacts{}
			t.Cleanup(func() { bootArtifacts = verifiedBootArtifacts{} })
			bin := t.TempDir()
			writeTestFile(t, filepath.Join(bin, "sudo"), "#!/bin/sh\nexit 0\n", 0755)
			writeTestFile(t, filepath.Join(bin, "firecracker"), "#!/bin/sh\nexec sleep 30\n", 0755)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			template := filepath.Join(dataDir, "template.ext4")
			writeTestFile(t, template, "not an ext4 superblock", 0644)
			if overlay {
				if err := os.Truncate(template, 128<<20); err != nil {
					t.Fatal(err)
				}
			}
			writeTestFile(t, template+".oci.json", `{"cmd":["/app"]}`, 0600)
			oldCommand, oldReady := diskToolCommand, bootReady
			t.Cleanup(func() { diskToolCommand = oldCommand; bootReady = oldReady })
			calls := []string{}
			diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				calls = append(calls, name)
				t.Setenv("NAOKI_GUEST_DISKS", "0") // Selection is frozen for this VM.
				for _, forbidden := range []string{"mkfs", "mke2fs", "e2fsck", "fsck", "resize2fs", "debugfs", "mount", "losetup", "tar", "rsync", "du", "rootfs-apply"} {
					if strings.HasPrefix(filepath.Base(name), forbidden) {
						t.Errorf("forbidden disk tool %s", name)
					}
				}
				if name != "cp" || len(args) != 3 || args[0] != "--sparse=always" {
					t.Errorf("unexpected disk command %s %q", name, args)
					return exec.CommandContext(ctx, "/usr/bin/false")
				}
				// macOS cp lacks --sparse. Simulate that one supported command on a tiny
				// fixture; production failure behavior is tested separately above.
				if err := copyFile(args[1], args[2]); err != nil {
					t.Error(err)
				}
				return exec.CommandContext(ctx, "/usr/bin/true")
			}
			reached := errors.New("test readiness boundary")
			bootReady = func(_ context.Context, v *vm, _ map[string]string) error {
				if v.diskBackend != guestDisksBackend || !reflect.DeepEqual(v.ociSpec.Cmd, []string{"/app"}) {
					t.Error(v.diskBackend, v.ociSpec)
				}
				raw, err := os.ReadFile(filepath.Join(v.vmDir, "config.json"))
				if err != nil {
					t.Error(err)
					return reached
				}
				var cfg map[string]any
				if err := json.Unmarshal(raw, &cfg); err != nil {
					t.Error(err)
					return reached
				}
				boot := cfg["boot-source"].(map[string]any)
				if boot["initrd_path"] != initramfsPath() {
					t.Error(boot)
				}
				drives := cfg["drives"].([]any)
				count := 2
				if overlay {
					count++
				}
				if len(drives) != count || drives[0].(map[string]any)["is_root_device"] != false {
					t.Error(drives)
				}
				files := []string{"rootfs.ext4", "ephemeral-0.ext4"}
				if overlay {
					files[0] = "upper.ext4"
					if !templateInUse(template) {
						t.Error("photo not retained")
					}
					root := drives[0].(map[string]any)
					if root["path_on_host"] != template || root["is_read_only"] != true {
						t.Error(root)
					}
					upper := drives[1].(map[string]any)
					if upper["path_on_host"] != filepath.Join(v.vmDir, "upper.ext4") || upper["is_read_only"] != false {
						t.Error(upper)
					}
					info, err := os.Stat(filepath.Join(v.vmDir, "upper.ext4"))
					if err != nil || info.Size() != 128<<20 {
						t.Fatal(info, err)
					}
					if n, err := allocatedFileBytes(filepath.Join(v.vmDir, "upper.ext4")); err != nil || n != 0 {
						t.Errorf("upper not empty sparse: %d %v", n, err)
					}
					if _, err := os.Stat(filepath.Join(v.vmDir, "rootfs.ext4")); !os.IsNotExist(err) {
						t.Error("root clone exists", err)
					}
					_, encoded, _ := strings.Cut(boot["boot_args"].(string), "naoki.disks=")
					disks, err := ecosystem.ParseBootDisks(encoded)
					want := []ecosystem.BootDisk{{Device: "vda", Path: "/", Overlay: true}, {Device: "vdb", New: true, Upper: true}, {Device: "vdc", Path: "/workspace", New: true}}
					if err != nil || !reflect.DeepEqual(disks, want) {
						t.Error(disks, err)
					}
				}
				for _, name := range files {
					info, err := os.Stat(filepath.Join(v.vmDir, name))
					if err != nil || info.Mode().Perm() != 0600 {
						t.Error(info, err)
					}
				}
				// If mounting is ever accidentally restored, this would contact the fake
				// control service or return an error rather than being a no-op.
				if err := mountEphemeralInPod(context.Background(), v, []ecosystem.WireMount{{Path: "/workspace"}}); err != nil {
					t.Error(err)
				}
				return reached
			}
			s := limitsServer()
			p := &project{jobID: "guard", vms: map[string]*vm{}, buildLimited: mode == "build", gateway: "10.57.1.1", subnetOctet: 1, nextPodHost: 2}
			spec := ecosystem.WireUnitSpec{Name: "vm", RootfsTemplate: template, RootfsSizeMB: 64}
			if err := s.reserveResources(p, []ecosystem.WireUnitSpec{spec}); err != nil {
				t.Fatal(err)
			}
			var err error
			if overlay {
				s.releaseResources(p)
				err = s.verifyImageBuildStep(context.Background(), &pendingImageBuild{fp: strings.Repeat("a", 64), ext4Path: template, diskBackend: guestDisksBackend}, "/", "true", 0)
			} else {
				_, err = s.bootEnvWithControlUpgrade(context.Background(), p, spec, true)
			}
			if !errors.Is(err, reached) {
				t.Fatal("boot did not reach readiness", err)
			}
			wantCalls := []string{"cp"}
			if overlay {
				wantCalls = []string{}
			}
			if templateInUse(template) {
				t.Error("failed boot retained photo")
			}
			if !reflect.DeepEqual(calls, wantCalls) {
				t.Fatal(calls)
			}
		})
	}
}

type rootOwnedInfo struct {
	os.FileInfo
	uid uint32
}

func (i rootOwnedInfo) Sys() any { return &syscall.Stat_t{Uid: i.uid} }

func TestGuestInitramfsJailStaging(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "initrd")
	j.UID, j.GID = os.Getuid(), os.Getgid()
	os.MkdirAll(j.VMDir, 0755)
	t.Setenv("NAOKI_INITRAMFS", filepath.Join(dataDir, "init.cpio"))
	writeTestFile(t, initramfsPath(), "cpio", 0444)
	cfg := map[string]any{"boot-source": map[string]any{"kernel_image_path": filepath.Join(dataDir, "vmlinux"), "initrd_path": initramfsPath()}, "drives": []any{}}
	if err := translateJailConfig(cfg, j.VMDir); err != nil {
		t.Fatal(err)
	}
	if cfg["boot-source"].(map[string]any)["initrd_path"] != "/resources/initramfs.cpio" {
		t.Fatal(cfg)
	}
	info, _ := os.Stat(initramfsPath())
	if !readOnlyJailResource(rootOwnedInfo{info, 0}) || readOnlyJailResource(rootOwnedInfo{info, 501}) {
		t.Fatal("bad owner validation")
	}
	err := stageJail(j, []string{initramfsPath()})
	if os.Geteuid() == 0 && err != nil || os.Geteuid() != 0 && err == nil {
		t.Fatal("root ownership not enforced", err)
	}
	linked, err := os.Stat(filepath.Join(j.root(), "resources", "initramfs.cpio"))
	if err != nil || !os.SameFile(info, linked) || linked.Mode().Perm() != 0444 {
		t.Fatal("initramfs not hardlinked read-only", err)
	}
}

func TestGuestBackendState(t *testing.T) {
	p := &project{vms: map[string]*vm{"guest": {diskBackend: guestDisksBackend}, "legacy": {diskBackend: legacyDisksBackend}}}
	state := snapshotDurableProject(p)
	if state.VMs["guest"].DiskBackend != guestDisksBackend || state.VMs["legacy"].DiskBackend != legacyDisksBackend {
		t.Fatal(state)
	}
	dir := t.TempDir()
	metadata := imageBuildMetadata{Version: 1, Fingerprint: "fp", DiskBackend: guestDisksBackend, HadEnv: true}
	if err := saveImageBuildMetadataRecord(dir, metadata); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pending.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got imageBuildMetadata
	if json.Unmarshal(raw, &got) != nil || !reflect.DeepEqual(got, metadata) {
		t.Fatal(string(raw))
	}
	if err := (&server{}).verifyImageBuildStep(context.Background(), &pendingImageBuild{restored: true, hadEnv: true}, "/", "true", 0); err == nil || !strings.Contains(err.Error(), "rebuild required") {
		t.Fatal(err)
	}
}

func TestGuestTemplateMetadataAndPublishedConfig(t *testing.T) {
	dir := t.TempDir()
	layoutDir := filepath.Join(dir, "layout")
	if _, err := buildOCIImage(strings.NewReader(strings.Repeat("\x00", 1024)), layoutDir, []string{"old"}); err != nil {
		t.Fatal(err)
	}
	spec := ecosystem.OCIStartSpec{Entrypoint: []string{"/entry"}, Cmd: []string{"new"}, Env: []string{"IMAGE=yes", "PATH=/image"}, WorkingDir: "/work"}
	if _, err := applyBuiltStartSpec(layoutDir, spec); err != nil {
		t.Fatal(err)
	}
	img, err := singleOCILayoutImage(layoutDir)
	if err != nil {
		t.Fatal(err)
	}
	config, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(config.Config.Cmd, spec.Cmd) || !reflect.DeepEqual(config.Config.Entrypoint, spec.Entrypoint) || config.Config.WorkingDir != spec.WorkingDir || !reflect.DeepEqual(config.Config.Env, append([]string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}, spec.Env...)) {
		t.Fatal(config.Config)
	}
	template := filepath.Join(dir, "template.ext4")
	raw, _ := json.Marshal(spec)
	writeTestFile(t, template+".oci.json", string(raw), 0600)
	got, err := readTemplateStartSpec(template)
	if err != nil || !reflect.DeepEqual(got, spec) {
		t.Fatal(got, err)
	}
	if _, err := readTemplateStartSpec(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing spec accepted")
	}
	t.Setenv("NAOKI_DISK_HELPER", "")
	if guestTemplateRootfsPath("image") == templateRootfsPath("image") {
		t.Fatal("shared namespace")
	}
}

func TestGuestBackendDiscoveredFromConfig(t *testing.T) {
	for _, backend := range []string{legacyDisksBackend, guestDisksBackend} {
		boot, err := bootSource(backend, "/kernel", "/initrd", "10.57.1.2", "10.57.1.1", nil)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "config.json")
		if err := writeJSONFile(file, map[string]any{"boot-source": boot}); err != nil {
			t.Fatal(err)
		}
		got, err := configDiskBackend(file)
		if err != nil {
			t.Fatal(err)
		}
		if (got == guestDisksBackend) != (backend == guestDisksBackend) {
			t.Fatal(got)
		}
	}
}

func TestKeepStoppedGuestRootMovesWithoutCopy(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "vm", "rootfs.ext4")
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte("disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "builds", "rootfs.ext4")
	err = keepStoppedGuestRoot(root, dest)
	if os.Geteuid() != 0 {
		if err == nil {
			t.Fatal("non-root photo retention must fail closed")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(dest)
	if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0o644 || !readOnlyJailResource(after) {
		t.Fatalf("photo %v %v, want the same root-owned inode with mode 0644", after, err)
	}
	parent, err := os.Stat(filepath.Dir(dest))
	if err != nil || parent.Mode().Perm() != 0700 || parent.Sys().(*syscall.Stat_t).Uid != 0 {
		t.Fatal(parent, err)
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatalf("build root still present: %v", err)
	}
	if err := os.Symlink(dest, root); err != nil {
		t.Fatal(err)
	}
	if err := keepStoppedGuestRoot(root, filepath.Join(dir, "other.ext4")); err == nil {
		t.Fatal("followed a symlinked build root")
	}
}

func TestOverlayPhotoJailStaging(t *testing.T) {
	c := jailTestData(t)
	photo := filepath.Join(dataDir, "image-builds", "build", "template.ext4")
	if err := os.MkdirAll(filepath.Dir(photo), 0700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, photo, "photo", 0644)
	before, err := os.Stat(photo)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"verify1", "verify2"} {
		j := jailTestReservation(t, c, name)
		if os.Geteuid() != 0 {
			j.UID, j.GID = os.Getuid(), os.Getgid()
		}
		if err := os.MkdirAll(j.VMDir, 0755); err != nil {
			t.Fatal(err)
		}
		cfg := map[string]any{
			"boot-source": map[string]any{"kernel_image_path": filepath.Join(dataDir, "vmlinux")},
			"drives":      []any{map[string]any{"path_on_host": photo, "is_read_only": true}},
		}
		if err := translateJailConfig(cfg, j.VMDir, photo); err != nil {
			t.Fatal(err)
		}
		if cfg["drives"].([]any)[0].(map[string]any)["path_on_host"] != "/resources/lower.ext4" {
			t.Fatal(cfg)
		}
		err := stageJail(j, []string{photo}, photo)
		if os.Geteuid() == 0 && err != nil || os.Geteuid() != 0 && err == nil {
			t.Fatal("photo owner validation", err)
		}
		for _, path := range []string{photo, filepath.Join(j.root(), "resources", "lower.ext4")} {
			info, err := os.Stat(path)
			if err != nil || !os.SameFile(before, info) || info.Mode().Perm() != 0644 || info.Sys().(*syscall.Stat_t).Uid != before.Sys().(*syscall.Stat_t).Uid {
				t.Fatalf("shared inode changed: %s %v %v", path, info, err)
			}
			if os.Geteuid() == 0 && (!readOnlyJailResource(info) || info.Sys().(*syscall.Stat_t).Uid == uint32(j.UID)) {
				t.Fatal("VM UID can write photo", info)
			}
		}
	}
	for _, mode := range []os.FileMode{0644, 0444, 0600, 0664, 0646} {
		if err := os.Chmod(photo, mode); err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(photo)
		want := mode == 0644 || mode == 0444
		if readOnlyJailResource(rootOwnedInfo{info, 0}) != want || readOnlyJailResource(rootOwnedInfo{info, 200000}) {
			t.Fatalf("unsafe photo mode/owner: %o", mode)
		}
	}
}

func TestOverlayVerifyReservation(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	p := &project{vms: map[string]*vm{}}
	photo := filepath.Join(dataDir, "photo.ext4")
	writeTestFile(t, photo, strings.Repeat("x", 8192), 0644)
	env := ecosystem.WireUnitSpec{Name: "verify", RootfsTemplate: photo, Mounts: []ecosystem.WireMount{{Path: "/data"}, {Path: "/cache"}}}
	if err := s.reserveResourcesWithOverlay(p, []ecosystem.WireUnitSpec{env}, context.Background(), true); err != nil {
		t.Fatal(err)
	}
	cost := s.reservations[p][env.Name]
	want := uint64(1+len(resolveEphemeralMounts(env.Mounts))) * ephemeralEstimateBytes
	if cost.rootfs != ephemeralEstimateBytes || cost.disk != want {
		t.Fatalf("reservation: %+v, want disk %d", cost, want)
	}
	s.releaseResources(p)
	if len(s.reservations) != 0 {
		t.Fatal("reservation leaked")
	}
}

func TestRestartCleansOverlayVerify(t *testing.T) {
	isolateLimits(t)
	vmDir := filepath.Join(dataDir, "vms", "verify", "build")
	if err := os.MkdirAll(vmDir, 0755); err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(dataDir, "photo.ext4")
	writeTestFile(t, photo, "photo", 0644)
	writeTestFile(t, filepath.Join(vmDir, "upper.ext4"), "upper", 0600)
	boot, err := bootSourceWithOverlay(guestDisksBackend, "/kernel", "/initrd", "", "", nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(vmDir, "config.json")
	if err := writeJSONFile(cfg, map[string]any{"boot-source": boot}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	launchedVMMs.Store(pid, cmd)
	t.Cleanup(func() { _ = stopFirecracker(pid) })
	oldRead := readCmdline
	readCmdline = func(int) (string, error) { return "firecracker --config-file " + cfg, nil }
	t.Cleanup(func() { readCmdline = oldRead })
	normal := liveVM{DiskBackend: legacyDisksBackend, VmDir: "keep"}
	live, err := cleanupOverlayVerifies([]liveVM{normal, {DiskBackend: guestDisksBackend, VmDir: vmDir, CfgPath: cfg, FcPID: pid}})
	if err != nil || !reflect.DeepEqual(live, []liveVM{normal}) || processAlive(pid) {
		t.Fatal(live, err)
	}
	gcOrphanVMDirs(map[string]struct{}{"keep": {}})
	if _, err := os.Stat(vmDir); !os.IsNotExist(err) {
		t.Fatal("verify disk survived GC", err)
	}
	if _, err := os.Stat(photo); err != nil {
		t.Fatal("GC removed photo", err)
	}
}

func TestVerifyOverlayOnlyForShareablePhotos(t *testing.T) {
	oldShareable := verifyPhotoShareable
	t.Cleanup(func() { verifyPhotoShareable = oldShareable })
	verifyPhotoShareable = func(info os.FileInfo) bool { return info.Mode().Perm() == 0o644 }
	dir := t.TempDir()
	shared, legacy := filepath.Join(dir, "shared.ext4"), filepath.Join(dir, "legacy.ext4")
	writeTestFile(t, shared, "photo", 0o644)
	writeTestFile(t, legacy, "photo", 0o600)
	link := filepath.Join(dir, "link.ext4")
	if err := os.Symlink(shared, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		backend, photo string
		want           bool
	}{
		{guestDisksBackend, shared, true},
		{guestDisksBackend, legacy, false},
		{guestDisksBackend, link, false},
		{guestDisksBackend, filepath.Join(dir, "missing.ext4"), false},
		{legacyDisksBackend, shared, false},
	} {
		if got := verifyUsesOverlay(tc.backend, tc.photo); got != tc.want {
			t.Errorf("verifyUsesOverlay(%s, %s) = %v, want %v", tc.backend, filepath.Base(tc.photo), got, tc.want)
		}
	}
}
