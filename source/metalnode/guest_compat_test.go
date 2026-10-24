package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

func TestGuestDisksReadoptionExecPTYAndRollback(t *testing.T) {
	for _, flag := range []string{"1", "0"} {
		t.Run("flag="+flag, func(t *testing.T) {
			isolateLimits(t)
			t.Setenv("NAOKI_GUEST_DISKS", flag)
			t.Setenv("NAOKI_DISK_HELPER", "1")
			dir := vsockTestDir(t)
			template := filepath.Join(templatesDir(), "retained.ext4")
			writeTestFile(t, template, "opaque template", 0600)
			root := filepath.Join(dir, "rootfs.ext4")
			writeTestFile(t, root, "opaque running disk", 0600)
			cfgPath := filepath.Join(dir, "config.json")
			cfg := map[string]any{"boot-source": map[string]any{"initrd_path": "/initrd", "boot_args": "quiet naoki.mode=boot"}, "vsock": vsockConfig(dir)}
			if err := writeJSONFile(cfgPath, cfg); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/sleep", "60")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			cleaned := false
			defer func() {
				if !cleaned {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			oldRead, oldLink, oldDisk := readCmdline, checkLinkExists, diskToolCommand
			t.Cleanup(func() { readCmdline = oldRead; checkLinkExists = oldLink; diskToolCommand = oldDisk })
			readCmdline = func(int) (string, error) { return "firecracker --config-file " + cfgPath, nil }
			checkLinkExists = func(string) bool { return true }
			diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				t.Errorf("disk operation during readoption: %s %v", name, args)
				return exec.CommandContext(ctx, "/usr/bin/false")
			}
			serveFakeVsock(t, dir, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/healthz":
					fmt.Fprintf(w, `{"init":%q}`, ecosystem.TrustedInitIdentity)
				case "/exec":
					io.WriteString(w, `{"exitCode":0,"stdout":"readopted"}`)
				case "/pty":
					c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
					if err != nil {
						return
					}
					defer c.Close()
					kind, data, err := c.ReadMessage()
					if err == nil {
						c.WriteMessage(kind, data)
					}
				default:
					t.Errorf("unexpected request (no boot spec/env resend): %s", r.URL.Path)
					http.Error(w, "unexpected", 500)
				}
			}))
			p := &project{jobID: "job", vms: map[string]*vm{"web": {diskBackend: guestDisksBackend, controlTransport: controlVsock, template: template, vmDir: dir, podIP: "192.0.2.1", tap: "tap", fcPID: cmd.Process.Pid, rootfs: root}}}
			state := emptyDurableState()
			state.Projects["job"] = snapshotDurableProject(p)
			statePath := filepath.Join(dataDir, "state.json")
			if err := writeRuntimeState(statePath, state); err != nil {
				t.Fatal(err)
			}
			state, err := loadRuntimeState(statePath)
			if err != nil {
				t.Fatal(err)
			}
			backend, err := configDiskBackend(cfgPath)
			if err != nil {
				t.Fatal(err)
			}
			live := []liveVM{{JobID: "job", Name: "web", VmDir: dir, DiskBackend: backend, ControlTransport: controlVsock, PodIP: "192.0.2.1", Tap: "tap", FcPID: cmd.Process.Pid, Rootfs: root}}
			merged := buildFromLiveWithOverlay(live, state)
			v, ok := adoptDurableVM(merged.Projects["job"].VMs["web"])
			if !ok || v.diskBackend != guestDisksBackend || !templateInUse(template) {
				t.Fatalf("adoption=%+v %v", v, ok)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result, err := podExec(ctx, v, ecosystem.WirePodExecRequest{Argv: []string{"true"}})
			if err != nil || result.Stdout != "readopted" {
				t.Fatal(result, err)
			}
			node := &server{projects: map[string]*project{"job": {vms: map[string]*vm{"web": v}}}}
			srv := httptest.NewServer(node.routes())
			defer srv.Close()
			c, _, err := (&websocket.Dialer{HandshakeTimeout: time.Second}).Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/projects/job/environments/web/pty", nil)
			if err != nil {
				t.Fatal(err)
			}
			c.SetReadDeadline(time.Now().Add(2 * time.Second))
			if err := c.WriteMessage(websocket.BinaryMessage, []byte("still serving")); err != nil {
				t.Fatal(err)
			}
			_, data, err := c.ReadMessage()
			c.Close()
			if err != nil || string(data) != "still serving" {
				t.Fatal(string(data), err)
			}
			if flag == "0" && (selectedDiskBackend() != legacyDisksBackend || !diskHelperEnabled()) {
				t.Fatal("new VMs not routed to H3")
			}
			t.Setenv("NAOKI_DISK_HELPER", "0")
			if flag == "0" && selectedDiskBackend() != legacyDisksBackend {
				t.Fatal("legacy rollback failed")
			}
			bin := t.TempDir()
			writeTestFile(t, filepath.Join(bin, "sudo"), "#!/bin/sh\nexit 0\n", 0755)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			cleanupVM(v)
			cleaned = true
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatal("running disk retained", err)
			}
			if templateInUse(template) {
				t.Fatal("template reference retained after destroy")
			}
			if _, err := os.Stat(template); err != nil {
				t.Fatal("destroy removed shared template", err)
			}
		})
	}
}

func TestGuestRestoredPendingBuildRequiresEnvRebuild(t *testing.T) {
	isolateLimits(t)
	tag := strings.Repeat("a", 64)
	dir := filepath.Join(dataDir, "image-builds", tag)
	writeTestFile(t, filepath.Join(dir, "template.ext4"), "opaque photo", 0600)
	if _, err := buildGuestOCI(strings.NewReader("opaque tar"), filepath.Join(dir, "layout"), v1.Config{}, 1024); err != nil {
		t.Fatal(err)
	}
	if err := saveImageBuildMetadataRecord(dir, imageBuildMetadata{Version: 1, Fingerprint: tag, DiskBackend: guestDisksBackend, HadEnv: true, BuiltAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAOKI_GUEST_DISKS", "0")
	s := limitsServer()
	if err := s.restoreImageBuilds(); err != nil {
		t.Fatal(err)
	}
	p := s.pendingBuild(tag)
	if p == nil || !p.hadEnv || !p.restored || p.env != nil || p.diskBackend != guestDisksBackend {
		t.Fatal(p)
	}
	if err := s.verifyImageBuildStep(context.Background(), p, "/", "true", 0); err == nil || !strings.Contains(err.Error(), "rebuild required") {
		t.Fatal(err)
	}

	for _, steps := range []string{`[]`, `["true"]`} {
		req := httptest.NewRequest(http.MethodPost, "/v1/image-builds/"+tag+"/verify", strings.NewReader(`{"steps":`+steps+`}`))
		req.SetPathValue("fingerprint", tag)
		rec := httptest.NewRecorder()
		s.handleImageVerify(rec, req)
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "rebuild required") {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	// Startup follows VM readoption: even an expired source photo is retained.
	p.builtAt = time.Now().Add(-24 * time.Hour)
	if err := saveImageBuildMetadataRecord(dir, imageBuildMetadata{Version: 1, Fingerprint: tag, DiskBackend: guestDisksBackend, HadEnv: true, BuiltAt: p.builtAt}); err != nil {
		t.Fatal(err)
	}
	retainTemplate(p.ext4Path)
	defer releaseTemplate(p.ext4Path)
	restarted := limitsServer()
	if err := restarted.restoreImageBuilds(); err != nil {
		t.Fatal(err)
	}
	if restarted.pendingBuild(tag) == nil {
		t.Fatal("startup expired a photo used by a readopted VM")
	}
}

func TestGuestCacheRetainsRunningTemplateAndPendingPhoto(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT", "1")
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_BYTES", "1")
	running := guestTemplateRootfsPath("sha256:" + strings.Repeat("a", 64))
	unused := guestTemplateRootfsPath("sha256:" + strings.Repeat("b", 64))
	keep := guestTemplateRootfsPath("sha256:" + strings.Repeat("c", 64))
	for _, path := range []string{running, unused, keep} {
		writeTestFile(t, path, "opaque photo", 0600)
	}
	retainTemplate(running)
	defer releaseTemplate(running)
	s := limitsServer()
	pending := pendingFixture(t, s, strings.Repeat("d", 64), time.Now())
	pending.diskBackend = guestDisksBackend
	if s.acquirePendingBuild(pending.fp) != pending {
		t.Fatal("acquire")
	}
	if err := enforceTemplateCacheBudget(keep); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{running, keep, pending.ext4Path} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(path, err)
		}
	}
	if _, err := os.Stat(unused); !os.IsNotExist(err) {
		t.Fatal("unused template retained", err)
	}
	s.expireImageBuilds(time.Now().Add(24 * time.Hour))
	if _, err := os.Stat(pending.ext4Path); err != nil {
		t.Fatal("active verify photo expired", err)
	}
	s.releasePendingBuild(pending, true)
	if _, err := os.Stat(pending.ext4Path); !os.IsNotExist(err) {
		t.Fatal("retired photo retained", err)
	}
}

func TestGuestPendingExpiryKeepsReadoptedVerifyPhoto(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	pending := pendingFixture(t, s, strings.Repeat("e", 64), time.Now().Add(-24*time.Hour))
	// Restart lost the active request, but readoption retained its source photo.
	retainTemplate(pending.ext4Path)
	defer releaseTemplate(pending.ext4Path)
	s.expireImageBuilds(time.Now())
	if _, err := os.Stat(pending.ext4Path); err != nil {
		t.Fatal("readopted VM photo deleted", err)
	}
	if err := s.startImageBuild(pending.fp); err == nil {
		t.Fatal("rebuild can replace an active photo")
	}
	releaseTemplate(pending.ext4Path)
	s.expireImageBuilds(time.Now())
	assertBuildRemoved(t, s, pending)
}

// Socket-free coverage of the restart boundary; the integration test above
// exercises the persisted vsock transport and PTY through the real API mux.
func TestGuestReadoptionDoesNotResendBootSpec(t *testing.T) {
	for _, flag := range []string{"1", "0"} {
		t.Run(flag, func(t *testing.T) {
			isolateLimits(t)
			t.Setenv("NAOKI_GUEST_DISKS", flag)
			oldRead, oldLink, oldDisk := readCmdline, checkLinkExists, diskToolCommand
			t.Cleanup(func() { readCmdline = oldRead; checkLinkExists = oldLink; diskToolCommand = oldDisk })
			dir := filepath.Join(dataDir, "vms", "job", "web")
			cfg := filepath.Join(dir, "config.json")
			readCmdline = func(int) (string, error) { return "firecracker --config-file " + cfg, nil }
			checkLinkExists = func(string) bool { return true }
			diskToolCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				t.Errorf("readoption disk command: %s", name)
				return exec.CommandContext(ctx, "/usr/bin/false")
			}
			var calls []string
			fakeBootControl(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.URL.Path)
				switch r.URL.Path {
				case "/healthz":
					fmt.Fprintf(w, `{"init":%q}`, ecosystem.TrustedInitIdentity)
				case "/exec":
					io.WriteString(w, `{"exitCode":0,"stdout":"alive"}`)
				default:
					t.Errorf("unexpected boot request %s", r.URL.Path)
				}
			}))
			p := &project{jobID: "job", vms: map[string]*vm{"web": {diskBackend: guestDisksBackend, vmDir: dir, podIP: "192.0.2.1"}}}
			state := emptyDurableState()
			state.Projects["job"] = snapshotDurableProject(p)
			path := filepath.Join(dataDir, "state.json")
			if err := writeRuntimeState(path, state); err != nil {
				t.Fatal(err)
			}
			state, err := loadRuntimeState(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, liveBackend := range []string{"", guestDisksBackend} {
				live := []liveVM{{JobID: "job", Name: "web", VmDir: dir, DiskBackend: liveBackend, PodIP: "192.0.2.1", Tap: "tap", FcPID: os.Getpid()}}
				merged := buildFromLiveWithOverlay(live, state)
				adopted, ok := adoptDurableVM(merged.Projects["job"].VMs["web"])
				if !ok || adopted.diskBackend != guestDisksBackend {
					t.Fatalf("adopted=%+v ok=%v", adopted, ok)
				}
				result, err := podExec(context.Background(), adopted, ecosystem.WirePodExecRequest{Argv: []string{"true"}})
				if err != nil || result.Stdout != "alive" {
					t.Fatal(result, err)
				}
			}
			if strings.Join(calls, ",") != "/healthz,/exec,/healthz,/exec" {
				t.Fatal(calls)
			}
		})
	}
}
