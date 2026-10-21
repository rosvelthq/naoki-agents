package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/v1"
)

func diskTestFrame(name string, body []byte) []byte {
	var out bytes.Buffer
	_ = writeDiskHeader(&out, diskFrame{name, int64(len(body))})
	out.Write(body)
	sum := sha256.Sum256(body)
	out.Write(sum[:])
	return out.Bytes()
}

func diskTestEnd() []byte {
	var out bytes.Buffer
	_ = writeDiskHeader(&out, diskFrame{})
	return out.Bytes()
}

func TestDiskStreamRejectsUntrustedFrames(t *testing.T) {
	valid := append(diskTestFrame("rootfs.ext4", []byte("data")), diskTestEnd()...)
	for _, name := range []string{"../escape", "/absolute", "layout/../escape", "layout/blobs/sha256/" + strings.Repeat("A", 64), "config.json", "rootfs.ext4/child"} {
		if _, err := readDiskStream(bytes.NewReader(append(diskTestFrame(name, nil), diskTestEnd()...)), t.TempDir(), func(string) bool { return true }); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	cases := map[string][]byte{
		"truncated":   valid[:len(valid)-1],
		"missing end": diskTestFrame("rootfs.ext4", []byte("data")),
		"duplicate":   append(append(diskTestFrame("rootfs.ext4", nil), diskTestFrame("rootfs.ext4", nil)...), diskTestEnd()...),
		"trailing":    append(append([]byte{}, valid...), 1),
	}
	corrupt := append([]byte{}, valid...)
	corrupt[int(binary.BigEndian.Uint32(corrupt[:4]))+4] ^= 1
	cases["checksum"] = corrupt
	var oversized bytes.Buffer
	_ = writeDiskHeader(&oversized, diskFrame{"rootfs.ext4", diskMaxRootfs + 1})
	cases["size"] = oversized.Bytes()
	var negative bytes.Buffer
	_ = writeDiskHeader(&negative, diskFrame{"rootfs.ext4", -1})
	cases["negative"] = negative.Bytes()
	cases["wrong blob hash"] = append(diskTestFrame("layout/blobs/sha256/"+strings.Repeat("a", 64), nil), diskTestEnd()...)
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := readDiskStream(bytes.NewReader(data), t.TempDir(), func(string) bool { return true }); err == nil {
				t.Fatal("accepted malformed stream")
			}
		})
	}
	if _, err := readDiskStream(bytes.NewReader(valid), t.TempDir(), func(string) bool { return false }); err == nil {
		t.Fatal("operation allowlist bypassed")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "layout")); err != nil {
		t.Fatal(err)
	}
	data := append(diskTestFrame("layout/index.json", []byte("{}")), diskTestEnd()...)
	if _, err := readDiskStream(bytes.NewReader(data), dir, func(string) bool { return true }); err == nil {
		t.Fatal("followed output symlink")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("wrote outside output tree")
	}
}

func TestDiskStreamRoundTripAndPrivateFiles(t *testing.T) {
	var stream bytes.Buffer
	if err := writeDiskStream(&stream, []diskInput{diskBytesInput("rootfs.ext4", bytes.Repeat([]byte{0}, 4096))}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files, err := readDiskStream(&stream, dir, func(name string) bool { return name == "rootfs.ext4" })
	if err != nil {
		t.Fatal(err)
	}
	if err := diskRootfsResult(files); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "rootfs.ext4"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("not private: %v %v", info, err)
	}
	if err := diskRootfsResult(map[string]int64{}); err == nil {
		t.Fatal("missing result accepted")
	}
	for _, size := range []int64{0, 1, 4097} {
		if err := diskRootfsResult(map[string]int64{"rootfs.ext4": size}); err == nil {
			t.Fatalf("accepted size %d", size)
		}
	}
	input := diskBytesInput("rootfs.ext4", []byte("short"))
	input.Size++
	if err := writeDiskStream(io.Discard, []diskInput{input}); err == nil {
		t.Fatal("short input accepted")
	}
	input.Size -= 2
	if err := writeDiskStream(io.Discard, []diskInput{input}); err == nil {
		t.Fatal("long input accepted")
	}
}

func TestDiskOCITransportAndDescriptorValidation(t *testing.T) {
	// Empty tar is enough to exercise compressed blobs, manifests and config.
	layout := filepath.Join(t.TempDir(), "layout")
	if _, err := buildOCIImage(bytes.NewReader(make([]byte, 1024)), layout, []string{"/bin/sh"}); err != nil {
		t.Fatal(err)
	}
	img, err := singleOCILayoutImage(layout)
	if err != nil {
		t.Fatal(err)
	}
	inputs, _, err := diskOCIInputs(img)
	if err != nil {
		t.Fatal(err)
	}
	var stream bytes.Buffer
	if err := writeDiskStream(&stream, inputs); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files, err := readDiskStream(&stream, dir, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	layout = filepath.Join(dir, "layout")
	got, err := validateDiskLayout(layout, files)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := img.ConfigName()
	if got != want.String() {
		t.Fatalf("digest %s != %s", got, want)
	}
	raw, err := os.ReadFile(filepath.Join(layout, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index v1.IndexManifest
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	index.Manifests[0].URLs = []string{"https://untrusted.invalid/blob"}
	changed, _ := json.Marshal(index)
	if err := os.WriteFile(filepath.Join(layout, "index.json"), changed, 0o600); err != nil {
		t.Fatal(err)
	}
	files["layout/index.json"] = int64(len(changed))
	if _, err := validateDiskLayout(layout, files); err == nil {
		t.Fatal("external URL accepted")
	}
	if err := os.WriteFile(filepath.Join(layout, "index.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	files["layout/index.json"] = int64(len(raw))
	files["rootfs.ext4"] = 4096
	if _, err := validateDiskLayout(layout, files); err == nil {
		t.Fatal("extra artifact accepted")
	}
	delete(files, "rootfs.ext4")
	delete(files, "layout/blobs/sha256/"+index.Manifests[0].Digest.Hex)
	if _, err := validateDiskLayout(layout, files); err == nil {
		t.Fatal("missing blob accepted")
	}
}

func TestDiskExchangeTruncationAndOperationAllowlist(t *testing.T) {
	for _, scenario := range []string{"ok", "truncated", "wrong artifact", "failure"} {
		t.Run(scenario, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, err := readDiskStream(r.Body, t.TempDir(), func(string) bool { return true }); err != nil {
					t.Error(err)
					return
				}
				if scenario == "failure" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				name := "rootfs.ext4"
				if scenario == "wrong artifact" {
					name = "layout/index.json"
				}
				frame := diskTestFrame(name, make([]byte, 4096))
				w.Write(frame)
				if scenario != "truncated" {
					w.Write(diskTestEnd())
				}
			})
			client := &http.Client{Transport: diskTestTransport{handler}}
			_, err := exchangeDiskStream(context.Background(), client, "http://helper/disk", "prepare", []diskInput{diskBytesInput("request.json", []byte("{}"))}, t.TempDir())
			if (err == nil) != (scenario == "ok") {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestDiskFlagFailsClosedBeforeHostTools(t *testing.T) {
	t.Setenv("NAOKI_DISK_HELPER", "")
	if diskHelperEnabled() {
		t.Fatal("enabled by default")
	}
	t.Setenv("NAOKI_DISK_HELPER", "1")
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "")
	dir := t.TempDir()
	disk := filepath.Join(dir, "disk.ext4")
	writeTestFile(t, disk, strings.Repeat("x", 4096), 0o600)
	tests := []struct {
		name string
		run  func() error
	}{
		{"prepare", func() error { return prepareRootfs(context.Background(), disk, nil, 0) }},
		{"inject", func() error { return injectVariables(disk, map[string]string{"X": "v"}) }},
		{"grow", func() error { return growRootfs(disk, 8) }},
		{"empty", func() error { return createEmptyExt4(filepath.Join(dir, "empty.ext4"), 8) }},
		{"build", func() error {
			return buildTemplateRootfs(context.Background(), "missing", "image", filepath.Join(dir, "out.ext4"), "missing")
		}},
		{"export", func() error {
			_, err := exportRootfsToOCI(context.Background(), "missing", disk, filepath.Join(dir, "layout"), `["/bin/sh"]`)
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.run()
			if err == nil || !strings.Contains(err.Error(), "requires NAOKI_FIRECRACKER_JAILER") {
				t.Fatalf("did not fail closed: %v", err)
			}
		})
	}
	got, _ := os.ReadFile(disk)
	if string(got) != strings.Repeat("x", 4096) {
		t.Fatal("failure changed original disk")
	}
	t.Setenv("NAOKI_DISK_HELPER", "")
	if err := injectVariables("nonexistent", nil); err != nil {
		t.Fatal("OFF no-op changed")
	}
	if err := growRootfs("nonexistent", 0); err != nil {
		t.Fatal("OFF no-op changed")
	}
}

func TestDiskHelperConfigUsesJailVsockAndNoNetwork(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vm")
	cfg := helperFCConfig(dir)
	if _, ok := cfg["network-interfaces"]; ok {
		t.Fatal("helper has a network")
	}
	if err := translateJailConfig(cfg, dir); err != nil {
		t.Fatal(err)
	}
	if cfg["vsock"].(map[string]any)["uds_path"] != jailVsockPath {
		t.Fatal("not jailed vsock")
	}
	for _, d := range cfg["drives"].([]any) {
		if !strings.HasPrefix(d.(map[string]any)["path_on_host"].(string), "/resources/") {
			t.Fatal("disk outside jail")
		}
	}
	limits, err := jailLimits(2, 2048)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(limits) != "[cpu.max=200000 100000 memory.max=2684354560 memory.swap.max=0]" {
		t.Fatalf("limits %v", limits)
	}
}

func TestDiskHelperRecoveryLeavesTenantReservations(t *testing.T) {
	oldDir := dataDir
	oldPIDs := listProcPIDs
	dataDir = t.TempDir()
	listProcPIDs = func() ([]int, error) { return nil, nil }
	t.Cleanup(func() { dataDir = oldDir; listProcPIDs = oldPIDs })
	for _, dir := range []string{filepath.Join(diskHelpersDir(), "op-abandoned", "vm"), filepath.Join(dataDir, "vms", "project", "vm")} {
		j := &vmJail{ID: jailID(dir), UID: 200000, GID: 200000, VMDir: dir, Base: filepath.Join(dataDir, "jailer"), ExecFile: "/usr/bin/firecracker", ParentCgroup: "nknode.service/microvms"}
		if strings.Contains(dir, "/vms/") {
			j.UID++
			j.GID++
		}
		if err := os.MkdirAll(jailRegistry(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(j.dir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := writeJSONFile(j.recordPath(), j); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("NAOKI_DISK_HELPER", "")
	if err := recoverDiskHelpers(); err != nil {
		t.Fatal(err)
	}
	jails, err := allJails()
	if err != nil || len(jails) != 1 || isDiskHelperJail(jails[0]) {
		t.Fatalf("reservations %v %v", jails, err)
	}
	entries, _ := os.ReadDir(diskHelpersDir())
	if len(entries) != 0 {
		t.Fatal("scratch retained")
	}
}

type diskTestTransport struct{ handler http.Handler }

func (tr diskTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	tr.handler.ServeHTTP(w, r)
	return w.Result(), nil
}

func TestDiskStreamCancellationClosesInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader, writer := io.Pipe()
	defer writer.Close()
	opened := make(chan struct{})
	done := make(chan error, 1)
	input := diskInput{diskFrame{"rootfs.ext4", 4096}, func() (io.ReadCloser, error) { close(opened); return reader, nil }}
	go func() { done <- writeDiskStreamContext(ctx, io.Discard, []diskInput{input}) }()
	<-opened
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled upload succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("upload did not unblock")
	}
}

func TestDiskAdmissionCancellation(t *testing.T) {
	diskHelperSlot <- struct{}{}
	defer func() { <-diskHelperSlot }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runDiskHelper(ctx, diskRequest{Version: 1, Operation: "empty", SizeMB: 1}, nil, t.TempDir()); err != context.Canceled {
		t.Fatalf("queued operation: %v", err)
	}
}

func TestDiskRecoveryAmbiguousIdentityPreservesFiles(t *testing.T) {
	oldDir, oldPIDs, oldCmd, oldProcess := dataDir, listProcPIDs, readCmdline, readJailProcess
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = oldDir; listProcPIDs = oldPIDs; readCmdline = oldCmd; readJailProcess = oldProcess })
	dir := filepath.Join(diskHelpersDir(), "op-ambiguous", "vm")
	j := &vmJail{ID: jailID(dir), UID: 200000, GID: 200000, VMDir: dir, Base: filepath.Join(dataDir, "jailer"), ExecFile: "/usr/bin/firecracker", ParentCgroup: "nknode.service/microvms"}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(jailRegistry(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(j.recordPath(), j); err != nil {
		t.Fatal(err)
	}
	listProcPIDs = func() ([]int, error) { return []int{os.Getpid()}, nil }
	readCmdline = func(int) (string, error) {
		return "firecracker\x00--id\x00" + j.ID + "\x00--config-file\x00/resources/config.json\x00", nil
	}
	readJailProcess = func(int) (jailProcess, error) { return jailProcess{}, fmt.Errorf("identity unavailable") }
	if err := recoverDiskHelpers(); err == nil {
		t.Fatal("ambiguous identity accepted")
	}
	if _, err := os.Stat(j.recordPath()); err != nil {
		t.Fatal("reservation removed")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("scratch removed")
	}
}
