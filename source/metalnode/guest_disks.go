package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"naokiagents/services/ecosystem"
)

const guestDisksBackend = "guest-disks"
const legacyDisksBackend = "legacy"

func selectedDiskBackend() string {
	if os.Getenv("NAOKI_GUEST_DISKS") == "1" {
		return guestDisksBackend
	}
	return legacyDisksBackend
}

// All host disk-tool processes, including scripts, use this injectable seam.
var diskToolCommand = exec.CommandContext
var bootReady = waitNkpodWithBootEnv

func diskCommand(name string, args ...string) *exec.Cmd {
	return diskToolCommand(context.Background(), name, args...)
}

func initramfsPath() string {
	if path := strings.TrimSpace(os.Getenv("NAOKI_INITRAMFS")); path != "" {
		return path
	}
	return filepath.Join(dataDir, "naoki-initramfs.cpio")
}

type verifiedBootArtifacts struct {
	once   sync.Once
	err    error
	inputs [4]string
	files  [2]os.FileInfo
}

var bootArtifacts verifiedBootArtifacts

func (v *verifiedBootArtifacts) verify(kernel, initrd, kernelPin, initrdPin string) error {
	inputs := [4]string{kernel, initrd, kernelPin, initrdPin}
	v.once.Do(func() {
		v.inputs = inputs
		for i, artifact := range []struct{ path, pin, name string }{{initrd, initrdPin, "NAOKI_INITRAMFS_SHA256"}, {kernel, kernelPin, "NAOKI_KERNEL_SHA256"}} {
			pin, err := hex.DecodeString(artifact.pin)
			if err != nil || len(pin) != sha256.Size {
				v.err = fmt.Errorf("guest-disks requires %s", artifact.name)
				return
			}
			file, err := os.Open(artifact.path)
			if err != nil {
				v.err = err
				return
			}
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				file.Close()
				v.err = fmt.Errorf("boot artifact must be a regular file")
				return
			}
			v.files[i] = info
			hash := sha256.New()
			_, err = io.Copy(hash, file)
			closeErr := file.Close()
			if err != nil {
				v.err = err
				return
			}
			if closeErr != nil {
				v.err = closeErr
				return
			}
			if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), artifact.pin) {
				v.err = fmt.Errorf("%s mismatch", artifact.name)
				return
			}
		}
	})
	if v.err != nil {
		return v.err
	}
	if inputs != v.inputs {
		return fmt.Errorf("boot artifact configuration changed; restart nknode to verify new pins")
	}
	for i, path := range []string{initrd, kernel} {
		info, err := os.Stat(path)
		prior := v.files[i]
		if err != nil || !os.SameFile(info, prior) || info.Size() != prior.Size() || !info.ModTime().Equal(prior.ModTime()) {
			return fmt.Errorf("pinned boot artifact changed; restart nknode to verify")
		}
	}
	return nil
}

// keepStoppedGuestRoot turns the stopped build VM's root into the verify photo
// without copying it. The VM must already be stopped: the disk inode is then
// unused, and its jail hardlink goes away with the jail. Ownership returns to
// root so a later VM that reuses the jail UID cannot open it.
func keepStoppedGuestRoot(root, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	if err := os.Chown(filepath.Dir(dest), 0, 0); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("build root is not a regular file")
	}
	if err := os.Rename(root, dest); err != nil {
		if !errors.Is(err, syscall.EXDEV) {
			return err
		}
		if err := cloneGuestRootfs(root, dest, 0); err != nil {
			return err
		}
	}
	if err := os.Lchown(dest, 0, 0); err != nil {
		return err
	}
	return os.Chmod(dest, 0644)
}

func cloneGuestRootfs(template, dest string, sizeMB int) error {
	if sizeMB < 0 || sizeMB > 32768 {
		return fmt.Errorf("guest rootfs size must be between 0 and 32768 MiB")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".rootfs-clone-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	if out, err := boundedCombinedOutput(diskCommand("cp", "--sparse=always", template, tmp.Name())); err != nil {
		return fmt.Errorf("sparse rootfs copy (no dense fallback): %w: %s", err, out)
	}
	info, err := os.Stat(tmp.Name())
	if err != nil {
		return err
	}
	if sizeMB > 0 {
		if err := os.Truncate(tmp.Name(), max(info.Size(), int64(sizeMB)<<20)); err != nil {
			return err
		}
	}
	if err := os.Chmod(tmp.Name(), 0600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

func createGuestWorkDisk(path string, sizeMB int) error {
	if sizeMB < 64 || int64(sizeMB) > int64(^uint64(0)>>1)>>20 {
		return fmt.Errorf("work disk size must be at least 64 MiB")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Truncate(int64(sizeMB) << 20); err != nil {
		file.Close()
		os.Remove(path)
		return err
	}
	return file.Close()
}

func checkBuildDisksForBackend(backend string, paths ...string) error {
	if backend != guestDisksBackend {
		return checkBuildDisks(paths...)
	}
	var total uint64
	for _, path := range paths {
		size, err := allocatedFileBytes(path)
		if err != nil {
			return err
		}
		total = addResource(total, size)
	}
	return (buildUsage{bytes: total}).check()
}

func bootSource(backend, kernel, initrd, podIP, gateway string, mounts []ecosystem.WireMount, importing ...bool) (map[string]any, error) {
	return bootSourceWithOverlay(backend, kernel, initrd, podIP, gateway, mounts, len(importing) > 0 && importing[0], false)
}

func bootSourceWithOverlay(backend, kernel, initrd, podIP, gateway string, mounts []ecosystem.WireMount, importing, overlay bool) (map[string]any, error) {
	args := fmt.Sprintf("console=ttyS0 reboot=k panic=1 pci=off systemd.unified_cgroup_hierarchy=0 init=/sbin/init ip=%s::%s:255.255.255.0", podIP, gateway)
	source := map[string]any{"kernel_image_path": kernel}
	if backend == guestDisksBackend {
		disks := []ecosystem.BootDisk{{Device: "vda", Path: "/", Import: importing, Overlay: overlay}}
		if overlay {
			disks = append(disks, ecosystem.BootDisk{Device: "vdb", Upper: true, New: true})
		}
		for _, m := range mounts {
			disks = append(disks, ecosystem.BootDisk{Device: fmt.Sprintf("vd%c", 'a'+len(disks)), Path: m.Path, New: true})
		}
		descriptor, err := ecosystem.EncodeBootDisks(disks)
		if err != nil {
			return nil, err
		}
		args = strings.Replace(args, " init=/sbin/init", "", 1) + " quiet naoki.mode=boot naoki.disks=" + descriptor
		source["initrd_path"] = initrd
	}
	if runtime.GOARCH == "arm64" && backend != guestDisksBackend {
		args = "keep_bootcon " + args
	}
	source["boot_args"] = args
	return source, nil
}

func readTemplateStartSpec(template string) (ecosystem.OCIStartSpec, error) {
	file, err := os.Open(template + ".oci.json")
	if err != nil {
		return ecosystem.OCIStartSpec{}, fmt.Errorf("template OCI metadata: %w", err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, ecosystem.BootSpecMaxBytes+1))
	if err != nil {
		return ecosystem.OCIStartSpec{}, err
	}
	if len(raw) > ecosystem.BootSpecMaxBytes {
		return ecosystem.OCIStartSpec{}, fmt.Errorf("template OCI metadata too large")
	}
	var spec ecosystem.OCIStartSpec
	err = json.Unmarshal(raw, &spec)
	return spec, err
}

func prepareVMRootfs(ctx context.Context, backend, path string, sizeMB int) error {
	if backend == guestDisksBackend {
		return nil
	}
	return prepareRootfs(ctx, path, sizeMB)
}
func createVMWorkDisk(backend, path string, sizeMB int) error {
	if backend == guestDisksBackend {
		return createGuestWorkDisk(path, sizeMB)
	}
	return createEmptyExt4(path, sizeMB)
}

func bootRootDrive(backend, path string) map[string]any {
	return map[string]any{"drive_id": "rootfs", "path_on_host": path, "is_root_device": backend != guestDisksBackend, "is_read_only": false}
}

// VERIFY is request-scoped. Stop its shared-photo users before pending-build
// recovery/expiry and let normal orphan GC remove their private disks/jails.
func cleanupOverlayVerifies(live []liveVM) ([]liveVM, error) {
	kept := make([]liveVM, 0, len(live))
	for _, v := range live {
		overlay := false
		if v.DiskBackend == guestDisksBackend {
			raw, err := os.ReadFile(v.CfgPath)
			if err != nil {
				return nil, err
			}
			var cfg fcConfigFile
			if err := json.Unmarshal(raw, &cfg); err != nil {
				return nil, err
			}
			for _, arg := range strings.Fields(cfg.BootSource.BootArgs) {
				if descriptor, ok := strings.CutPrefix(arg, "naoki.disks="); ok {
					disks, err := ecosystem.ParseBootDisks(descriptor)
					if err != nil {
						return nil, err
					}
					overlay = disks[0].Overlay
				}
			}
		}
		if !overlay {
			kept = append(kept, v)
			continue
		}
		if !isFirecrackerPID(v.FcPID, v.VmDir) {
			return nil, fmt.Errorf("overlay verify process identity changed")
		}
		if err := stopFirecracker(v.FcPID); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(2 * time.Second)
		for processAlive(v.FcPID) {
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("overlay verify process still alive after stop")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	return kept, nil
}
