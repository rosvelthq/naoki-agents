package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type diskRequest struct {
	Version   int               `json:"version"`
	Operation string            `json:"operation"`
	Env       map[string]string `json:"env,omitempty"`
	SizeMB    int               `json:"sizeMB,omitempty"`
	Cmd       []string          `json:"cmd,omitempty"`
}

// Only invoked inside the trusted helper image, via nkpod's dedicated mode.
// Each microVM accepts one job; even a compromised filesystem parser cannot
// affect a later job because both boot and scratch disks are discarded.
func runDiskWorker(stdin io.Reader, stdout io.Writer) error {
	if err := os.Mkdir("/work/input", 0o700); err != nil {
		return err
	}
	if err := os.Mkdir("/work/output", 0o700); err != nil {
		return err
	}
	files, err := readDiskStream(stdin, "/work/input", func(string) bool { return true })
	if err != nil {
		return err
	}
	raw, err := os.ReadFile("/work/input/request.json")
	if err != nil {
		return err
	}
	var req diskRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return err
	}
	if req.Version != 1 || req.SizeMB < 0 || int64(req.SizeMB) > diskMaxRootfs>>20 {
		return fmt.Errorf("invalid helper request")
	}
	// Never inherit the host flag or credentials. Commands below use only the
	// trusted image's binaries/scripts, not executables from the customer disk.
	os.Unsetenv("NAOKI_DISK_HELPER")
	os.Setenv("TMPDIR", "/work")
	switch req.Operation {
	case "empty":
		if len(files) != 1 || req.SizeMB == 0 {
			return fmt.Errorf("invalid empty disk request")
		}
		err = createEmptyExt4("/work/output/rootfs.ext4", req.SizeMB)
	case "build":
		delete(files, "request.json")
		if _, err := validateDiskLayout("/work/input/layout", files); err != nil {
			return err
		}
		if req.SizeMB > 0 {
			os.Setenv("NAOKI_ROOTFS_SIZE_MB", strconv.Itoa(req.SizeMB))
		}
		err = runScriptWithEnv(context.Background(), "/opt/naoki/build-rootfs-from-oci.sh", []string{
			"NAOKI_OCI_BACKEND=disk-helper", "NAOKI_NKNODE_BIN=/usr/local/bin/nknode", "NAOKI_ROOTFS_MAX_MB=32768",
		}, "helper-layout", "/work/output/rootfs.ext4", "/usr/local/bin/nkpod", "/usr/local/lib/naoki/mount-ext4")
	case "prepare", "export":
		if len(files) != 2 || files["rootfs.ext4"] <= 0 {
			return fmt.Errorf("expected disk and request only")
		}
		disk := "/work/input/rootfs.ext4"
		if req.Operation == "prepare" {
			// Repair first, including disks left dirty by a stopped workload.
			if err = repairDisk(disk); err == nil {
				err = growRootfs(disk, req.SizeMB)
			}
			if err == nil {
				err = prepareGuestDisk(disk, req.Env)
			}
			if err == nil {
				err = os.Rename(disk, "/work/output/rootfs.ext4")
			}
		} else {
			var cmd []byte
			cmd, err = json.Marshal(req.Cmd)
			if err == nil {
				_, err = exportRootfsToOCI(context.Background(), "/opt/naoki/export-rootfs-to-oci.sh", disk, "/work/output/layout", string(cmd))
			}
		}
	default:
		return fmt.Errorf("unknown helper operation")
	}
	if err != nil {
		return err
	}
	var inputs []diskInput
	err = filepath.WalkDir("/work/output", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel("/work/output", path)
		if err != nil {
			return err
		}
		// Build script leaves its own cache stamp; it is not a protocol artifact.
		if req.Operation == "build" && name == "rootfs.stamp" {
			return nil
		}
		if diskNameLimit(name) == 0 || (req.Operation == "export" && !strings.HasPrefix(name, "layout/")) {
			return fmt.Errorf("unexpected helper output %s", name)
		}
		input, err := diskFileInput(name, path)
		if err != nil {
			return err
		}
		inputs = append(inputs, input)
		return nil
	})
	if err != nil {
		return err
	}
	return writeDiskStream(stdout, inputs)
}

func repairDisk(path string) error {
	out, err := boundedCombinedOutput(exec.Command("e2fsck", "-y", "-f", path))
	if err != nil {
		if status, ok := err.(*exec.ExitError); !ok || status.ExitCode() != 1 {
			return fmt.Errorf("repair disk: %w: %s", err, out)
		}
	}
	return nil
}

// Upgrade control on verification clones of pre-H2 pending builds as well. The
// workload and its startup configuration remain intact; the new agent uses vsock.
func prepareGuestDisk(path string, env map[string]string) (err error) {
	mnt, err := os.MkdirTemp("/work", "prepare-")
	if err != nil {
		return err
	}
	if out, mountErr := boundedCombinedOutput(exec.Command("mount", "-t", "ext4", "-o", "nodev,nosuid,noexec", path, mnt)); mountErr != nil {
		return fmt.Errorf("mount disk: %w: %s", mountErr, out)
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
	nkpod, err := os.ReadFile("/usr/local/bin/nkpod")
	if err != nil {
		return err
	}
	if err := replaceRootFile(root, "usr/local/bin/nkpod", nkpod, 0o755); err != nil {
		return err
	}
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	contents, err := runtimeEnvContents(keys, env)
	if err != nil {
		return err
	}
	return replaceRootFile(root, "usr/local/lib/naoki/runtime.env", contents, 0o600)
}
