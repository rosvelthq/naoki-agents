//go:build linux

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func runGuestMode(mode string) error {
	if os.Getpid() != 1 {
		return fmt.Errorf("%s mode requires PID 1", mode)
	}
	switch mode {
	case "init":
		for _, fs := range []struct{ path, kind string }{{"/proc", "proc"}, {"/sys", "sysfs"}, {"/dev", "devtmpfs"}} {
			if err := os.MkdirAll(fs.path, 0755); err != nil {
				return err
			}
			if err := unix.Mount(fs.kind, fs.path, fs.kind, 0, ""); err != nil {
				return err
			}
		}
		if err := attachGuestConsole(); err != nil {
			return err
		}
		raw, err := os.ReadFile("/proc/cmdline")
		if err != nil {
			return err
		}
		steps, err := planGuestInit(string(raw))
		if err != nil {
			return err
		}
		return executeGuestInit(steps, linuxInit{})
	case "pid1":
		return runGuestPID1()
	default:
		return fmt.Errorf("unknown guest mode")
	}
}

func trustedInitAgent() bool {
	exe, err := os.Executable()
	return err == nil && exe == "/.naoki/nkpod"
}

type linuxInit struct{}

func (linuxInit) Apply(step initStep) error {
	switch step.Kind {
	case "import":
		return importGuestRoot(step.Target, step.Device)
	case "seed":
		if err := waitGuestDevice(step.Device); err != nil {
			return err
		}
		disk, err := os.OpenFile(step.Device, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer disk.Close()
		size, err := blockDeviceBytes(disk)
		if err != nil {
			return err
		}
		if size < seedSize {
			return fmt.Errorf("work disk smaller than seed")
		}
		seed, err := os.Open("/seed-ext4.gz")
		if err != nil {
			return err
		}
		defer seed.Close()
		if err := writeSparseSeed(disk, seed); err != nil {
			return err
		}
		return disk.Sync()
	case "mount", "lower":
		if err := waitGuestDevice(step.Device); err != nil {
			return err
		}
		if err := initMountDir(step.Target); err != nil {
			return err
		}
		if step.Kind == "lower" {
			// The block device is read-only too. Recovery must fail, never be
			// skipped with noload or write to the shared photo.
			return unix.Mount(step.Device, step.Target, "ext4", unix.MS_RDONLY, "ro")
		}
		// Online resize zeroes new inode tables when noinit_itable is set (the
		// groups are marked INODE_ZEROED), which allocates the host's sparse
		// file. Grow first with the default and switch to noinit_itable after.
		return unix.Mount(step.Device, step.Target, "ext4", 0, "")
	case "grow":
		if err := growGuestDisk(step.Device, step.Target); err != nil {
			return err
		}
		// Stops the lazy-init thread from zeroing the new groups later.
		return unix.Mount("", step.Target, "", unix.MS_REMOUNT, "noinit_itable")
	case "empty":
		return os.RemoveAll(filepath.Join(step.Target, "lost+found"))
	case "overlay":
		for _, target := range []string{"/upper/upper", "/upper/work", step.Target} {
			if err := initMountDir(target); err != nil {
				return err
			}
		}
		return unix.Mount("overlay", step.Target, "overlay", 0, "lowerdir=/lower,upperdir=/upper/upper,workdir=/upper/work")
	case "trusted":
		if err := initMountDir(step.Target); err != nil {
			return err
		}
		if err := unix.Mount("tmpfs", step.Target, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=0755,size=128m"); err != nil {
			return err
		}
		in, err := os.Open("/proc/self/exe")
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(filepath.Join(step.Target, "nkpod"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0555)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		return unix.Mount("", step.Target, "", unix.MS_REMOUNT|unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV, "")
	case "switch":
		return switchGuestRoot(step.Target)
	default:
		return fmt.Errorf("unknown init step %q", step.Kind)
	}
}

// Before chroot, reject image symlinks at mount destinations: an absolute link
// must never redirect a mount over the trusted initramfs or another work disk.
func initMountDir(target string) error {
	current := "/"
	for _, part := range strings.Split(strings.TrimPrefix(target, "/"), "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			if err := os.Mkdir(current, 0755); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe mount destination %s", current)
		}
	}
	return nil
}

func blockDeviceBytes(file *os.File) (uint64, error) {
	var size uint64
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, file.Fd(), unix.BLKGETSIZE64, uintptr(unsafe.Pointer(&size)))
	if errno != 0 {
		return 0, errno
	}
	return size, nil
}

func growGuestDisk(device, target string) error {
	disk, err := os.Open(device)
	if err != nil {
		return err
	}
	defer disk.Close()
	size, err := blockDeviceBytes(disk)
	if err != nil {
		return err
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(target, &fs); err != nil {
		return err
	}
	blocks, err := resizeTarget(size, uint64(fs.Bsize))
	if err != nil {
		return err
	}
	mount, err := os.Open(target)
	if err != nil {
		return err
	}
	defer mount.Close()
	// _IOW('f', 16, __u64), identical on Linux amd64 and arm64.
	const ext4IOCResizeFS = 0x40086610
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, mount.Fd(), ext4IOCResizeFS, uintptr(unsafe.Pointer(&blocks)))
	if errno != 0 {
		return fmt.Errorf("EXT4_IOC_RESIZE_FS %s to %d blocks (%d bytes): %w; check resize_inode/meta_bg capacity", device, blocks, size, errno)
	}
	return nil
}

func switchGuestRoot(root string) error {
	var fs unix.Statfs_t
	if err := unix.Statfs("/", &fs); err != nil {
		return err
	}
	if fs.Type != unix.RAMFS_MAGIC && fs.Type != unix.TMPFS_MAGIC {
		return fmt.Errorf("refusing switch_root outside initramfs")
	}
	for _, name := range []string{"proc", "sys", "dev"} {
		dest := filepath.Join(root, name)
		if err := initMountDir(dest); err != nil {
			return err
		}
		if err := unix.Mount("/"+name, dest, "", unix.MS_MOVE, ""); err != nil {
			return err
		}
	}
	info, err := os.Lstat("/")
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("missing root device identity")
	}
	if err := os.Chdir(root); err != nil {
		return err
	}
	// Like busybox, release initramfs files before MS_MOVE. Never traverse another
	// filesystem (including /lower and /upper). Those mounts stay on the old
	// initramfs: only newroot is moved, then chroot/cwd and exec discard access
	// to the old root. No old-root directory descriptor reaches the workload.
	if err := removeInitramfs("/", uint64(st.Dev)); err != nil {
		return err
	}
	if err := unix.Mount(".", "/", "", unix.MS_MOVE, ""); err != nil {
		return err
	}
	if err := unix.Chroot("."); err != nil {
		return err
	}
	if err := os.Chdir("/"); err != nil {
		return err
	}
	return unix.Exec("/.naoki/nkpod", []string{"/.naoki/nkpod", "pid1"}, []string{"PATH=" + workloadPath})
}

func removeInitramfs(dir string, device uint64) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(name)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("missing inode device")
		}
		if uint64(st.Dev) != device {
			continue
		}
		if info.IsDir() {
			if err := removeInitramfs(name, device); err != nil {
				return err
			}
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func waitGuestDevice(path string) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		info, err := os.Stat(path)
		if err == nil {
			if info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
				return fmt.Errorf("%s is not a block device", path)
			}
			return nil
		}
		if !os.IsNotExist(err) || time.Now().After(deadline) {
			return fmt.Errorf("waiting for block device %s: %w", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The two-file initramfs deliberately has no /dev/console node. Reattach stdio
// after devtmpfs is mounted; the kernel may have entered /init with closed fds.
func attachGuestConsole() error {
	fd, err := unix.Open("/dev/console", unix.O_RDWR, 0)
	if err != nil {
		return err
	}
	if fd > 2 {
		defer unix.Close(fd)
	}
	for target := 0; target < 3; target++ {
		if fd != target {
			if err := unix.Dup3(fd, target, 0); err != nil {
				return err
			}
		}
	}
	return nil
}
