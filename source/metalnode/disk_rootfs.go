package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The OFF branch deliberately preserves the previous order and no-op behavior.
func prepareRootfs(ctx context.Context, path string, env map[string]string, sizeMB int) error {
	if diskHelperEnabled() {
		return diskPrepareRootfs(ctx, path, env, sizeMB)
	}
	if err := injectVariables(path, env); err != nil {
		return fmt.Errorf("runtime env: %w", err)
	}
	return growRootfs(path, sizeMB)
}

func diskRootfsResult(files map[string]int64) error {
	size, ok := files["rootfs.ext4"]
	if !ok || len(files) != 1 || size == 0 || size%4096 != 0 {
		return fmt.Errorf("invalid helper disk output")
	}
	return nil
}

func diskPrepareRootfs(ctx context.Context, path string, env map[string]string, sizeMB int) error {
	input, err := diskFileInput("rootfs.ext4", path)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".disk-result-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files, err := runDiskHelper(ctx, diskRequest{Version: 1, Operation: "prepare", Env: env, SizeMB: sizeMB}, []diskInput{input}, dir)
	if err != nil {
		return err
	}
	if err := diskRootfsResult(files); err != nil {
		return err
	}
	expected := max(input.Size, int64(sizeMB)<<20)
	if files["rootfs.ext4"] != expected {
		return fmt.Errorf("helper changed disk size unexpectedly")
	}
	return os.Rename(filepath.Join(dir, "rootfs.ext4"), path)
}

func diskBuildTemplate(ctx context.Context, image, template string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	_, pin, err := diskHelperImage()
	if err != nil {
		return err
	}
	ensureDockerConfigHome(currentUserHome)
	img, err := resolveOCIImage(ctx, image)
	if err != nil {
		return err
	}
	inputs, digest, err := diskOCIInputs(img)
	if err != nil {
		return err
	}
	sizeMB := 0
	if value := os.Getenv("NAOKI_ROOTFS_SIZE_MB"); value != "" {
		sizeMB, err = strconv.Atoi(value)
		if err != nil || sizeMB <= 0 || int64(sizeMB) > diskMaxRootfs>>20 {
			return fmt.Errorf("invalid NAOKI_ROOTFS_SIZE_MB for helper")
		}
	}
	stamp := strings.TrimSuffix(template, ".ext4") + ".stamp"
	key := fmt.Sprintf("disk-helper-v1 %s %s %d\n", pin, digest, sizeMB)
	if data, err := os.ReadFile(stamp); err == nil && string(data) == key {
		if info, err := os.Stat(template); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return nil
		}
	}
	dir, err := os.MkdirTemp(filepath.Dir(template), ".disk-template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files, err := runDiskHelper(ctx, diskRequest{Version: 1, Operation: "build", SizeMB: sizeMB}, inputs, dir)
	if err != nil {
		return err
	}
	if err := diskRootfsResult(files); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "stamp"), []byte(key), 0o600); err != nil {
		return err
	}
	// Invalidate first: a crash between renames must never pair a new disk with
	// an old valid stamp (including when a tag moves back to its old digest).
	if err := os.Remove(stamp); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(filepath.Join(dir, "rootfs.ext4"), template); err != nil {
		return err
	}
	return os.Rename(filepath.Join(dir, "stamp"), stamp)
}

func diskExportRootfs(ctx context.Context, path, layoutDir, cmdJSON string) (string, error) {
	req := diskRequest{Version: 1, Operation: "export"}
	if err := decodeDiskCommand(cmdJSON, &req); err != nil {
		return "", err
	}
	input, err := diskFileInput("rootfs.ext4", path)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Dir(layoutDir), ".disk-export-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	files, err := runDiskHelper(ctx, req, []diskInput{input}, dir)
	if err != nil {
		return "", err
	}
	digest, err := validateDiskLayout(filepath.Join(dir, "layout"), files)
	if err != nil {
		return "", err
	}
	// Callers stage into a fresh directory. Never replace an existing layout.
	if _, err := os.Lstat(layoutDir); !os.IsNotExist(err) {
		return "", fmt.Errorf("export destination exists or is inaccessible")
	}
	if err := os.Rename(filepath.Join(dir, "layout"), layoutDir); err != nil {
		return "", err
	}
	return digest, nil
}

func diskEmptyRootfs(path string, sizeMB int) error {
	if sizeMB <= 0 {
		sizeMB = defaultEphemeralMB
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".disk-empty-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	files, err := runDiskHelper(context.Background(), diskRequest{Version: 1, Operation: "empty", SizeMB: sizeMB}, nil, dir)
	if err != nil {
		return err
	}
	if err := diskRootfsResult(files); err != nil {
		return err
	}
	if files["rootfs.ext4"] != int64(sizeMB)<<20 {
		return fmt.Errorf("incorrect empty disk size")
	}
	return os.Rename(filepath.Join(dir, "rootfs.ext4"), path)
}

func decodeDiskCommand(raw string, req *diskRequest) error {
	if len(raw) > int(diskMaxMetadata) {
		return fmt.Errorf("export command too large")
	}
	if err := json.Unmarshal([]byte(raw), &req.Cmd); err != nil {
		return err
	}
	if req.Cmd == nil {
		return fmt.Errorf("export command must be an array")
	}
	return nil
}
