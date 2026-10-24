//go:build linux

package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
	"naokiagents/services/ecosystem"
)

func importGuestRoot(target, device string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	// Bound the initial blocking connect too; the stream uses the context and
	// pollable file deadlines after the connection is established.
	timeout := unix.NsecToTimeval((30 * time.Second).Nanoseconds())
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &timeout); err != nil {
		unix.Close(fd)
		return err
	}
	if err := unix.Connect(fd, &unix.SockaddrVM{CID: 2, Port: ecosystem.GuestImportPort}); err != nil {
		unix.Close(fd)
		return err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		unix.Close(fd)
		return err
	}
	conn := os.NewFile(uintptr(fd), "import-vsock")
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	return runGuestImport(conn, func() error {
		root, err := os.OpenRoot(target)
		if err != nil {
			return err
		}
		var fs unix.Statfs_t
		if err := unix.Statfs(target, &fs); err != nil {
			root.Close()
			return err
		}
		im := imageImport{root: root, ops: nativeImageMetadata{}, maxBytes: ecosystem.GuestImageMaxBytes, maxFiles: ecosystem.GuestImageMaxFiles, maxFileBytes: int64(fs.Blocks) * fs.Bsize}
		if err := receiveGuestLayers(ctx, conn, &im); err != nil {
			root.Close()
			return err
		}
		root.Close()
		unix.Sync()
		if err := unix.Unmount(target, 0); err != nil {
			return fmt.Errorf("unmount import root: %w", err)
		}
		if err := ecosystem.WriteGuestImageRecord(conn, ecosystem.GuestImageRecord{Type: "import-done", Bytes: im.bytes, Files: im.files}); err != nil {
			return err
		}
		rec, err := ecosystem.ReadGuestImageRecord(conn)
		if err != nil {
			return err
		}
		if rec.Type != "photo-taken" {
			return fmt.Errorf("expected photo-taken")
		}
		return unix.Mount(device, target, "ext4", 0, "noinit_itable")
	})
}

var exportingImage atomic.Bool

func handleImageExport(w http.ResponseWriter, r *http.Request) {
	if !trustedInitAgent() {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if !exportingImage.CompareAndSwap(false, true) {
		http.Error(w, "export already started", http.StatusConflict)
		return
	}
	// PID 1 acknowledges this marker before it can start another workload.
	if err := os.WriteFile("/run/naoki/export-request", nil, 0600); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	if err := quiesceGuest(ctx); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	unix.Sync()
	if err := unix.Mount("", "/", "", unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
		http.Error(w, fmt.Sprintf("remount root read-only (busy root cannot be exported): %v", err), 500)
		return
	}
	root, err := os.OpenRoot("/")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer root.Close()
	w.Header().Set("Content-Type", "application/x-tar")
	// tar emits 512-byte headers; unbuffered, each one becomes its own vsock
	// packet through the chunked response.
	out := bufio.NewWriterSize(w, 1<<20)
	if err := newImageExport().stream(ctx, root, out); err != nil {
		panic(http.ErrAbortHandler)
	}
	if err := out.Flush(); err != nil {
		panic(http.ErrAbortHandler)
	}
}

func quiesceGuest(ctx context.Context) error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout quiescing guest processes")
		}
		if _, err := os.Stat("/run/naoki/export-ready"); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout killing guest processes")
		}
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return err
		}
		found := false
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err != nil || pid <= 1 || pid == os.Getpid() {
				continue
			}
			// Exclude only kernel threads; zombies are reaped by PID 1.
			status, err := os.ReadFile("/proc/" + e.Name() + "/stat")
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			fields := strings.Fields(string(status)[strings.LastIndex(string(status), ")")+1:])
			if len(fields) > 0 && fields[0] == "Z" {
				found = true
				continue
			}
			if len(fields) < 7 {
				return fmt.Errorf("invalid process stat for %d", pid)
			}
			flags, err := strconv.ParseUint(fields[6], 10, 64)
			if err != nil {
				return err
			}
			const kernelThread = 0x00200000
			if flags&kernelThread != 0 {
				continue
			}
			found = true
			if err := unix.Kill(pid, unix.SIGKILL); err != nil && err != unix.ESRCH {
				return err
			}
		}
		if !found {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}
