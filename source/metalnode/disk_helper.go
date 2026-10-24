package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// One helper at a time across stage/prod served by this daemon. The existing
// serve lock and jail UID registry also exclude a second daemon on this dataDir.
var diskHelperSlot = make(chan struct{}, 1)

func diskHelperEnabled() bool {
	value := os.Getenv("NAOKI_DISK_HELPER")
	return value == "1" || value == "true"
}

func diskHelperImage() (string, string, error) {
	if !jailerEnabled() {
		return "", "", fmt.Errorf("NAOKI_DISK_HELPER requires NAOKI_FIRECRACKER_JAILER")
	}
	path := os.Getenv("NAOKI_DISK_HELPER_IMAGE")
	expected := os.Getenv("NAOKI_DISK_HELPER_IMAGE_SHA256")
	if !filepath.IsAbs(path) || !validDiskHash(expected) {
		return "", "", fmt.Errorf("disk helper requires absolute image path and SHA256 pin")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != 0 || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 || info.Size() > 2<<30 {
		return "", "", fmt.Errorf("helper image must be root-owned, regular, not group/world writable, at most 2 GiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return "", "", fmt.Errorf("helper image SHA256 mismatch")
	}
	return path, expected, nil
}

func diskHelpersDir() string { return filepath.Join(dataDir, "disk-helpers") }
func isDiskHelperJail(j *vmJail) bool {
	return filepath.Dir(filepath.Dir(j.VMDir)) == diskHelpersDir() && filepath.Base(j.VMDir) == "vm" && strings.HasPrefix(filepath.Base(filepath.Dir(j.VMDir)), "op-")
}

func stopDiskHelper(pid int) error {
	if _, ok := watchedVMMs.Load(pid); ok {
		return stopFirecracker(pid)
	}
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	if p, err := os.FindProcess(pid); err == nil {
		_, _ = p.Wait()
	}
	for i := 0; i < 100; i++ {
		if !processAlive(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("helper process %d still alive; retaining reservation and scratch", pid)
}

// Run before ordinary discovery, even with the flag OFF. Helpers have no TAP
// and must never be adopted as tenant VMs. Identity ambiguity is fail-closed.
func recoverDiskHelpers() error {
	jails, err := allJails()
	if err != nil {
		return err
	}
	if _, err := jailUIDs(jails); err != nil {
		return err
	}
	for _, j := range jails {
		if !isDiskHelperJail(j) {
			continue
		}
		pid, err := findJailedPID(j)
		if err != nil {
			return err
		}
		if err := stopDiskHelper(pid); err != nil {
			return err
		}
		if err := removeJail(j); err != nil {
			return err
		}
		if err := os.RemoveAll(filepath.Dir(j.VMDir)); err != nil {
			return err
		}
		log.Printf("disk-helper: recovered abandoned operation %s", j.ID)
	}
	// No reservations/processes remain here; remove pre-reservation scratch too.
	entries, err := os.ReadDir(diskHelpersDir())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "op-") {
			if err := os.RemoveAll(filepath.Join(diskHelpersDir(), entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func helperFCConfig(vmDir string) map[string]any {
	cfg := map[string]any{
		"boot-source":    map[string]any{"kernel_image_path": filepath.Join(dataDir, "vmlinux"), "boot_args": "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda rw init=/sbin/disk-helper-init"},
		"machine-config": map[string]any{"vcpu_count": 2, "mem_size_mib": 2048},
		"vsock":          vsockConfig(vmDir),
		"drives": []any{
			map[string]any{"drive_id": "rootfs", "path_on_host": filepath.Join(vmDir, "rootfs.ext4"), "is_root_device": true, "is_read_only": false},
			map[string]any{"drive_id": "scratch", "path_on_host": filepath.Join(vmDir, "ephemeral-0.ext4"), "is_root_device": false, "is_read_only": false},
		},
	}
	applyNestedVirtPolicy(cfg, runtime.GOARCH, os.Getenv("NAOKI_EXPOSE_NESTED_VIRT"))
	return cfg
}

// Output is private staging supplied by the caller. Nothing gets published until
// the entire stream validates AND the VMM has exited. Never fall back to host IO.
func runDiskHelper(ctx context.Context, req diskRequest, inputs []diskInput, output string) (files map[string]int64, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	select {
	case diskHelperSlot <- struct{}{}:
		defer func() { <-diskHelperSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	image, _, err := diskHelperImage()
	if err != nil {
		return nil, err
	}
	if req.Version != 1 || req.SizeMB < 0 || int64(req.SizeMB) > diskMaxRootfs>>20 {
		return nil, fmt.Errorf("invalid helper request")
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if len(raw) > int(diskMaxMetadata) {
		return nil, fmt.Errorf("helper request too large")
	}
	inputs = append([]diskInput{diskBytesInput("request.json", raw)}, inputs...)
	if err := os.MkdirAll(diskHelpersDir(), 0o700); err != nil {
		return nil, err
	}
	op, err := os.MkdirTemp(diskHelpersDir(), "op-")
	if err != nil {
		return nil, err
	}
	var jail *vmJail
	var pid int
	defer func() {
		cleanupErr := stopDiskHelper(pid)
		if cleanupErr == nil && jail != nil {
			jailMu.Lock()
			cleanupErr = removeJail(jail)
			jailMu.Unlock()
		}
		if cleanupErr == nil {
			cleanupErr = os.RemoveAll(op)
		}
		if cleanupErr != nil {
			err = fmt.Errorf("helper cleanup: %v (operation: %v)", cleanupErr, err)
		}
	}()
	vmDir := filepath.Join(op, "vm")
	var jc jailConfig
	jail, jc, err = prepareVMJail(vmDir, 2, 2048)
	if err != nil {
		return nil, err
	}
	if jail == nil {
		return nil, fmt.Errorf("helper jail required")
	}
	if err = cloneRootfsForVM(image, filepath.Join(vmDir, "rootfs.ext4")); err != nil {
		return nil, err
	}
	// Raw sparse backing store: mkfs and all scratch mounts happen in the guest.
	scratch, err := os.OpenFile(filepath.Join(vmDir, "ephemeral-0.ext4"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	err = scratch.Truncate(128 << 30)
	closeErr := scratch.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	cfg := helperFCConfig(vmDir)
	if err = translateJailConfig(cfg, vmDir); err != nil {
		return nil, err
	}
	if err = writeJSONFile(filepath.Join(vmDir, "config.json"), cfg); err != nil {
		return nil, err
	}
	if err = stageJail(jail, []string{filepath.Join(dataDir, "vmlinux"), filepath.Join(vmDir, "rootfs.ext4"), filepath.Join(vmDir, "ephemeral-0.ext4"), filepath.Join(vmDir, "config.json")}); err != nil {
		return nil, err
	}
	console := &guestConsole{}
	pid, err = startJailedFirecracker(jail, jc.Binary, 2, 2048, console)
	if err != nil {
		return nil, err
	}
	log.Printf("disk-helper: started id=%s pid=%d operation=%s", jail.ID, pid, req.Operation)
	v := &vm{controlTransport: controlVsock, vmDir: vmDir}
	bootCtx, bootCancel := context.WithTimeout(ctx, 2*time.Minute)
	exited := watchVMM(bootCtx, pid, bootCancel)
	err = waitNkpod(bootCtx, v)
	bootCancel()
	if err != nil {
		err = vmmBootError(exited, err)
		_ = stopDiskHelper(pid)
		console.logFailure(jail.ID)
		return nil, err
	}
	client := v.controlClient()
	defer client.CloseIdleConnections()
	return exchangeDiskStream(ctx, client, "http://"+v.controlHost(nkpodPort)+"/disk", req.Operation, inputs, output)
}

func exchangeDiskStream(ctx context.Context, client *http.Client, url, operation string, inputs []diskInput, output string) (map[string]int64, error) {
	uploadCtx, cancelUpload := context.WithCancel(ctx)
	defer cancelUpload()
	reader, writer := io.Pipe()
	sent := make(chan error, 1)
	go func() {
		err := writeDiskStreamContext(uploadCtx, writer, inputs)
		writer.CloseWithError(err)
		sent <- err
	}()
	defer reader.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, reader)
	if err != nil {
		reader.CloseWithError(err)
		cancelUpload()
		<-sent
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		reader.CloseWithError(err)
		cancelUpload()
		<-sent
		return nil, err
	}
	defer response.Body.Close()
	// Close wakes the producer if a guest rejected the upload early.
	reader.Close()
	cancelUpload()
	if err := <-sent; err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("disk helper HTTP status %d", response.StatusCode)
	}
	return readDiskStream(response.Body, output, func(name string) bool {
		if operation == "export" {
			return strings.HasPrefix(name, "layout/")
		}
		return name == "rootfs.ext4"
	})
}
