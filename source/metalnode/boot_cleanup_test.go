package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"naokiagents/services/ecosystem"
)

// The helper is an ordinary listener process, never a VM. Running the test
// binary via PATH avoids dependencies on socat, Python, or Linux /proc.
func TestBootCleanupListenerHelper(t *testing.T) {
	if os.Getenv("BOOT_CLEANUP_HELPER") != "1" {
		return
	}
	arg := os.Getenv("BOOT_CLEANUP_LISTEN")
	port, _, _ := strings.Cut(strings.TrimPrefix(arg, "TCP-LISTEN:"), ",")
	ln, err := net.Listen("tcp4", "127.0.0.1:"+port)
	if err != nil {
		os.Exit(2)
	}
	defer ln.Close()
	bootCleanupAppend(os.Getenv("BOOT_CLEANUP_PIDS"), fmt.Sprintf("%d %s\n", os.Getpid(), port))
	bootCleanupAppend(os.Getenv("BOOT_CLEANUP_TRACE"), "forward-start:"+port+"\n")
	// The file is written only after Listen succeeded; the existing listener
	// ownership seam observes that acknowledgement on every platform.
	if err := os.WriteFile(filepath.Join(os.Getenv("BOOT_CLEANUP_LISTENERS"), port), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		os.Exit(3)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			os.Exit(4)
		}
		conn.Close()
	}
}

func bootCleanupAppend(path, line string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if _, err := io.WriteString(f, line); err != nil {
		panic(err)
	}
}

type bootCleanupFixture struct {
	t                    *testing.T
	s                    *server
	p                    *project
	bin, trace, template string
	pids, listeners      string
	ready                *os.File
	processes            []*watchedVMM
	contexts             []context.Context
	baselinePorts        map[int]bool
	baselineReservations map[*project]map[string]resourceCommitment
	baselineLedger       string
	baselineTemplates    map[string]int
}

func newBootCleanupFixture(t *testing.T) *bootCleanupFixture {
	t.Helper()
	bin := ownersSandbox(t)
	// Darwin's Unix-socket path limit is shorter than testing.T's default
	// temporary paths. Keep the actual filesystem sandbox short on both OSes.
	shortDir, err := os.MkdirTemp("/tmp", "boot-cleanup-")
	if err != nil {
		t.Fatal(err)
	}
	dataDir = shortDir
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })
	t.Setenv("NAOKI_METALNODE_STATE", filepath.Join(dataDir, "state.json"))
	f := &bootCleanupFixture{t: t, bin: bin, s: limitsServer()}
	f.p = &project{jobID: "cleanup", bridge: "br-fixture", gateway: "10.57.1.1", subnetOctet: 1, nextPodHost: 2, vms: map[string]*vm{}}
	f.s.projects[f.p.jobID] = f.p
	f.trace, f.pids, f.listeners = filepath.Join(dataDir, "trace"), filepath.Join(dataDir, "pids"), filepath.Join(dataDir, "listeners")
	ownersWrite(t, f.trace, "")
	ownersWrite(t, f.pids, "")
	if err := os.Mkdir(f.listeners, 0700); err != nil {
		t.Fatal(err)
	}
	f.ready = ownersFIFO(t)
	block := ownersFIFO(t)
	t.Setenv("BOOT_CLEANUP_TRACE", f.trace)
	t.Setenv("BOOT_CLEANUP_PIDS", f.pids)
	t.Setenv("BOOT_CLEANUP_LISTENERS", f.listeners)
	t.Setenv("BOOT_CLEANUP_DATA", dataDir)
	t.Setenv("BOOT_CLEANUP_FAIL", "")
	t.Setenv("BOOT_CLEANUP_IMPORT_SOCKET", "")
	t.Setenv("NAOKI_GUEST_DISKS", "1")
	t.Setenv("NAOKI_DISK_HELPER", "0")
	t.Setenv("NAOKI_METALNODE_DISABLE_POD_EGRESS", "1")
	t.Setenv("NAOKI_METALNODE_DISABLE_GUEST_FIREWALL", "1")
	t.Setenv("NAOKI_EPHEMERAL_MOUNT_SIZE_MB", "64")
	t.Setenv("NAOKI_INITRAMFS", filepath.Join(dataDir, "init.cpio"))
	for path, contents := range map[string]string{filepath.Join(dataDir, "vmlinux"): "kernel", initramfsPath(): "initrd"} {
		ownersWrite(t, path, contents)
	}
	t.Setenv("NAOKI_KERNEL_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte("kernel"))))
	t.Setenv("NAOKI_INITRAMFS_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte("initrd"))))
	bootArtifacts = verifiedBootArtifacts{}
	t.Cleanup(func() { bootArtifacts = verifiedBootArtifacts{} })
	f.template = filepath.Join(dataDir, "template.ext4")
	ownersWrite(t, f.template, "opaque disk")
	ownersWrite(t, f.template+".oci.json", `{}`)
	// Nonzero prior ownership catches over-release as well as leaked retains.
	retainTemplate(f.template)
	t.Cleanup(func() { releaseTemplate(f.template) })
	ownersScript(t, bin, "cp", "while [ \"${1#--}\" != \"$1\" ]; do shift; done\nexec /bin/cp \"$@\"\n")
	ownersScript(t, bin, "sudo", "exec \"$@\"\n")
	ownersScript(t, bin, "ip", `printf 'ip:%s\n' "$*" >> "$BOOT_CLEANUP_TRACE"
case "$1 $2" in
  'tuntap add')
    [ "$BOOT_CLEANUP_FAIL" != tap ] || exit 23
    touch "$BOOT_CLEANUP_DATA/$3.tap"
    ;;
  'link set')
    if [ "$4" = up ]; then
      case "$BOOT_CLEANUP_FAIL" in
        work) mkdir "$BOOT_CLEANUP_DATA/vms/cleanup/api/ephemeral-0.ext4" ;;
        config) mkdir "$BOOT_CLEANUP_DATA/vms/cleanup/api/config.json" ;;
      esac
    fi
    ;;
  'link delete')
    for dir in "$BOOT_CLEANUP_DATA"/vms/cleanup/*; do
      [ -d "$dir" ] && printf 'tap-dir:%s\n' "$(basename "$dir")" >> "$BOOT_CLEANUP_TRACE"
    done
    rm -f "$BOOT_CLEANUP_DATA/$3.tap"
    ;;
esac
`)
	ownersScript(t, bin, "firecracker", fmt.Sprintf("printf 'vmm-start\\n' >> \"$BOOT_CLEANUP_TRACE\"\nprintf x > %q\nread -r line < %q\n", f.ready.Name(), block.Name()))
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ownersScript(t, bin, "socat", fmt.Sprintf("export BOOT_CLEANUP_HELPER=1 BOOT_CLEANUP_LISTEN=\"$1\"\nexec %q -test.run '^TestBootCleanupListenerHelper$'\n", exe))
	oldReady, oldOwns, oldGroup := bootReady, ownsForwardListener, signalForwardGroup
	oldMin, oldMax, oldHost := portMin, portMax, publishHost
	portMu.Lock()
	oldPorts := usedPorts
	usedPorts = map[int]bool{1: true}
	portMu.Unlock()
	publishHost = "127.0.0.1"
	// Find two adjacent available ports, without assuming a host-specific range.
	for portMin = 22000; portMin < 32000; portMin += 2 {
		if hostPortFree(portMin) && hostPortFree(portMin+1) {
			break
		}
	}
	portMax = portMin + 1
	ownsForwardListener = func(pid, port int) bool {
		raw, err := os.ReadFile(filepath.Join(f.listeners, strconv.Itoa(port)))
		return err == nil && string(raw) == strconv.Itoa(pid)
	}
	signalForwardGroup = func(pid int) error {
		bootCleanupAppend(f.trace, fmt.Sprintf("forward-stop:%d\n", pid))
		return oldGroup(pid)
	}
	bootReady = func(ctx context.Context, v *vm, _ map[string]string) error {
		f.observeReady(ctx, v)
		return errors.New("fixture readiness failure")
	}
	t.Cleanup(func() {
		bootReady, ownsForwardListener, signalForwardGroup = oldReady, oldOwns, oldGroup
		portMin, portMax, publishHost = oldMin, oldMax, oldHost
		portMu.Lock()
		usedPorts = oldPorts
		portMu.Unlock()
	})
	// Keep console logging in the same append-only trace as the fake commands.
	traceFile, err := os.OpenFile(f.trace, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	oldLog := log.Writer()
	log.SetOutput(traceFile)
	t.Cleanup(func() { log.SetOutput(oldLog); traceFile.Close() })
	ledger, err := openHostAdmission(t.TempDir(), "", jailUIDInterval{})
	if err != nil {
		t.Fatal(err)
	}
	f.s.admission = ledger
	t.Cleanup(func() { ledger.lifetime.Close() })
	peer := &project{jobID: "unrelated", vms: map[string]*vm{}}
	if err := f.s.reserveResources(peer, []ecosystem.WireUnitSpec{{Name: "keep", Memory: 1 << 30}}); err != nil {
		t.Fatal(err)
	}
	// Last-resort fixture cleanup must also run after a mutation-induced failure.
	t.Cleanup(func() {
		for _, v := range f.processes {
			_ = stopFirecracker(v)
		}
		raw, _ := os.ReadFile(f.pids)
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 {
				pid, _ := strconv.Atoi(fields[0])
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		for _, v := range f.p.vms {
			cleanupVM(v)
		}
		if f.p.ttlTimer != nil {
			f.p.ttlTimer.Stop()
		}
	})
	return f
}

type bootCleanupHandle struct {
	processHandle
	trace string
}

func (h bootCleanupHandle) Release() error {
	// Release follows the sole Wait: the process is already reaped here.
	bootCleanupAppend(h.trace, "process\n")
	return h.processHandle.Release()
}

type bootCleanupConn struct {
	net.Conn
	trace string
}

func (c bootCleanupConn) Close() error {
	bootCleanupAppend(c.trace, "sessions\n")
	return c.Conn.Close()
}

func (f *bootCleanupFixture) observeReady(ctx context.Context, v *vm) {
	f.t.Helper()
	ownersAwait(f.t, f.ready)
	v.process.process.handle = bootCleanupHandle{v.process.process.handle, f.trace}
	f.processes = append(f.processes, v.process)
	f.contexts = append(f.contexts, ctx)
	a, b := net.Pipe()
	f.t.Cleanup(func() { a.Close(); b.Close() })
	if _, err := v.controlSessions.dial(context.Background(), "", "", func(context.Context, string, string) (net.Conn, error) {
		return bootCleanupConn{a, f.trace}, nil
	}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *bootCleanupFixture) spec(name string) ecosystem.WireUnitSpec {
	return ecosystem.WireUnitSpec{Name: name, RootfsTemplate: f.template, RootfsSizeMB: 64}
}

func (f *bootCleanupFixture) snapshot() {
	f.t.Helper()
	portMu.Lock()
	f.baselinePorts = maps.Clone(usedPorts)
	portMu.Unlock()
	f.baselineReservations = make(map[*project]map[string]resourceCommitment)
	for p, r := range f.s.reservations {
		f.baselineReservations[p] = maps.Clone(r)
	}
	raw, err := os.ReadFile(filepath.Join(f.s.admission.dir, "default.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.baselineLedger = string(raw)
	templateUsers.Lock()
	f.baselineTemplates = maps.Clone(templateUsers.paths)
	templateUsers.Unlock()
}

func (f *bootCleanupFixture) assertRestored(names ...string) {
	f.t.Helper()
	for _, name := range names {
		path := filepath.Join(dataDir, "vms", f.p.jobID, name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			f.t.Errorf("VM directory survived: %s (%v)", path, err)
		}
	}
	taps, err := filepath.Glob(filepath.Join(dataDir, "*.tap"))
	if err != nil || len(taps) != 0 {
		f.t.Errorf("TAP state changed: %v (%v)", taps, err)
	}
	for _, process := range f.processes {
		select {
		case <-process.done:
		default:
			f.t.Error("fake firecracker survived")
		}
		if !process.stopped || !process.process.released {
			f.t.Error("VMM ownership not released")
		}
	}
	raw, _ := os.ReadFile(f.pids)
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		if err := syscall.Kill(pid, 0); err == nil {
			f.t.Errorf("forward process %d survived", pid)
		}
		port, _ := strconv.Atoi(fields[1])
		if !hostPortFree(port) {
			f.t.Errorf("forward listener %d survived", port)
		}
	}
	portMu.Lock()
	ports := maps.Clone(usedPorts)
	portMu.Unlock()
	if !reflect.DeepEqual(ports, f.baselinePorts) {
		f.t.Errorf("port leases changed: got %v, before %v", ports, f.baselinePorts)
	}
	if !reflect.DeepEqual(f.s.reservations, f.baselineReservations) {
		f.t.Errorf("reservation ledger changed: got %v, before %v", f.s.reservations, f.baselineReservations)
	}
	raw, err = os.ReadFile(filepath.Join(f.s.admission.dir, "default.json"))
	if err != nil || string(raw) != f.baselineLedger {
		f.t.Errorf("host admission ledger changed: got %s, before %s (%v)", raw, f.baselineLedger, err)
	}
	templateUsers.Lock()
	refs := maps.Clone(templateUsers.paths)
	templateUsers.Unlock()
	if !reflect.DeepEqual(refs, f.baselineTemplates) {
		f.t.Errorf("template retains changed: got %v, before %v", refs, f.baselineTemplates)
	}
	for _, ctx := range f.contexts {
		if ctx.Err() != context.Canceled {
			f.t.Error("boot context was not cancelled on exit")
		}
	}
	if len(f.p.vms) != 0 {
		f.t.Errorf("VM registration survived rollback: %v", f.p.vms)
	}
}

func (f *bootCleanupFixture) assertOrder(events ...string) {
	f.t.Helper()
	raw, err := os.ReadFile(f.trace)
	if err != nil {
		f.t.Fatal(err)
	}
	rest := string(raw)
	for _, event := range events {
		index := strings.Index(rest, event)
		if index < 0 {
			f.t.Fatalf("cleanup order missing %q after preceding events:\n%s", event, raw)
		}
		rest = rest[index+len(event):]
	}
}

func (f *bootCleanupFixture) reserve(specs ...ecosystem.WireUnitSpec) {
	f.t.Helper()
	if err := f.s.reserveResources(f.p, specs); err != nil {
		f.t.Fatal(err)
	}
	f.snapshot()
}

func TestBootCleanupPartialAcquisition(t *testing.T) {
	for _, stage := range []string{"clone", "tap", "rootfs", "work", "config", "vmm"} {
		t.Run(stage, func(t *testing.T) {
			f := newBootCleanupFixture(t)
			spec := f.spec("api")
			backend := guestDisksBackend
			t.Setenv("BOOT_CLEANUP_FAIL", stage)
			switch stage {
			case "clone":
				ownersScript(t, f.bin, "cp", "exit 23\n")
			case "rootfs":
				backend = legacyDisksBackend
				f.s.scripts = t.TempDir()
				ownersScript(t, f.s.scripts, "ensure-kernel.sh", "exit 0\n")
				src := t.TempDir()
				t.Setenv("NAOKI_NAOKIPOD_SRC", src)
				ownersWrite(t, filepath.Join(src, "main.go"), "fixture")
				ownersWrite(t, filepath.Join(f.s.scripts, "naoki-mount-ext4", "main.go"), "fixture")
				ownersScript(t, f.bin, "go", "printf fixture > \"$4\"\n")
				ownersScript(t, f.bin, "e2fsck", "exit 23\n")
			case "vmm":
				// Exec itself fails, rather than an asynchronously exiting VMM.
				if err := os.Chmod(filepath.Join(f.bin, "firecracker"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			f.reserve(spec)
			_, err := f.s.bootEnvUsingBackend(context.Background(), f.p, spec, false, backend)
			want := map[string]string{"clone": "sparse rootfs copy", "tap": "network:", "rootfs": "prepare rootfs:", "work": "ephemeral volume", "config": "config.json", "vmm": "firecracker"}[stage]
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("did not reach %s failure: %v", stage, err)
			}
			f.assertRestored("api")
			if stage != "tap" && stage != "clone" {
				f.assertOrder("ip:tuntap add", "ip:link delete", "tap-dir:api")
			}
		})
	}
}

func TestBootCleanupReadinessAndCancellation(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelled), func(t *testing.T) {
			f := newBootCleanupFixture(t)
			spec := f.spec("api")
			f.reserve(spec)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if cancelled {
				entered := make(chan struct{})
				bootReady = func(ctx context.Context, v *vm, _ map[string]string) error {
					f.observeReady(ctx, v)
					close(entered)
					<-ctx.Done()
					return ctx.Err()
				}
				done := make(chan error, 1)
				go func() { <-entered; cancel(); done <- nil }()
				t.Cleanup(func() { _ = ownersResult(t, done) })
			}
			_, err := f.s.bootEnv(ctx, f.p, spec)
			if err == nil || cancelled && !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected boot result: %v", err)
			}
			f.assertRestored("api")
			f.assertOrder("sessions\n", "process\n", "guest console (untrusted)", "ip:link delete", "tap-dir:api")
		})
	}
}

func TestBootCleanupPortForwardFailure(t *testing.T) {
	for _, count := range []int{1, 2} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			f := newBootCleanupFixture(t)
			portMax = portMin + count - 1
			bootReady = func(ctx context.Context, v *vm, _ map[string]string) error { f.observeReady(ctx, v); return nil }
			spec := f.spec("api")
			for i := 0; i <= count; i++ {
				spec.Ports = append(spec.Ports, ecosystem.WirePort{Port: 8080 + i})
			}
			f.reserve(spec)
			_, err := f.s.bootEnv(context.Background(), f.p, spec)
			if err == nil || !strings.Contains(err.Error(), "no host ports available") {
				t.Fatalf("did not reach forward allocation failure: %v", err)
			}
			f.assertRestored("api")
			raw, _ := os.ReadFile(f.pids)
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(lines) != count {
				t.Fatalf("started %d forwards, want %d", len(lines), count)
			}
			events := []string{}
			for _, line := range lines {
				events = append(events, "forward-stop:"+strings.Fields(line)[0]+"\n")
			}
			f.assertOrder(append(events, "process\n", "guest console (untrusted)", "ip:link delete", "tap-dir:api")...)
		})
	}
}

func TestBootCleanupCreateRollback(t *testing.T) {
	for _, networkFailure := range []bool{false, true} {
		t.Run(fmt.Sprint(networkFailure), func(t *testing.T) {
			f := newBootCleanupFixture(t)
			f.snapshot()
			// RootfsTemplate is an internal-only (json:"-") input. Restore it
			// at the existing create hook, then exercise the real boot path.
			f.s.bootEnvironment = func(ctx context.Context, p *project, spec ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
				spec.RootfsTemplate = f.template
				return f.s.bootEnv(ctx, p, spec)
			}
			calls := 0
			bootReady = func(ctx context.Context, v *vm, _ map[string]string) error {
				f.observeReady(ctx, v)
				calls++
				if calls == 2 && !networkFailure {
					return errors.New("second VM failed")
				}
				return nil
			}
			refreshes := 0
			f.s.refreshNetwork = func(context.Context, *project) error {
				refreshes++
				if len(f.p.vms) != 2 {
					t.Error("refresh ran before both VMs committed")
				}
				return errors.New("network refresh failed")
			}
			body, _ := json.Marshal(ecosystem.WireProvisionRequest{Units: []ecosystem.WireUnitSpec{f.spec("api"), f.spec("worker")}})
			r := httptest.NewRequest(http.MethodPost, "/projects/cleanup", strings.NewReader(string(body)))
			r.SetPathValue("projectId", f.p.jobID)
			w := httptest.NewRecorder()
			f.s.handleCreate(w, r)
			if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"failed"`) || calls != 2 {
				t.Fatalf("create did not reach rollback: %d %s, boots=%d", w.Code, w.Body.String(), calls)
			}
			if networkFailure != (refreshes == 1) {
				t.Fatalf("refreshes=%d", refreshes)
			}
			f.assertRestored("api", "worker")
			if !networkFailure {
				f.assertOrder("guest console (untrusted)", "tap-dir:worker", "forward-stop:", "ip:link delete "+tapName(f.p.jobID, "api"))
			}
		})
	}
}

func TestBootCleanupSuccess(t *testing.T) {
	f := newBootCleanupFixture(t)
	bootReady = func(ctx context.Context, v *vm, _ map[string]string) error { f.observeReady(ctx, v); return nil }
	spec := f.spec("api")
	f.reserve(spec)
	response, err := f.s.bootEnv(context.Background(), f.p, spec)
	if err != nil {
		t.Fatal(err)
	}
	v := f.p.vms["api"]
	if v == nil || response.Name != "api" || len(v.forwards) != 1 {
		t.Fatalf("VM not registered: %+v", response)
	}
	if f.contexts[0].Err() != context.Canceled {
		t.Fatal("successful boot did not cancel boot context")
	}
	if v.process.stopped || v.forwards[0].closed || !usedPorts[v.publishedPorts[0]] {
		t.Fatal("successful boot cleaned up a live resource")
	}
	for _, path := range []string{v.vmDir, filepath.Join(dataDir, v.tap+".tap")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("successful boot lost resource", err)
		}
	}
	raw, _ := os.ReadFile(f.trace)
	if strings.Contains(string(raw), "ip:link delete") || strings.Contains(string(raw), "forward-stop:") || strings.Contains(string(raw), "guest console (untrusted)") {
		t.Fatalf("successful boot aborted:\n%s", raw)
	}
	// Explicit rollback afterwards verifies transfer of the same resources.
	f.s.removeEnvironment(f.p, "api")
	f.assertRestored("api")
}

// The fake VMM speaks the real import protocol; no disk parser or VM runs.
func TestBootCleanupImportHelper(t *testing.T) {
	if os.Getenv("BOOT_CLEANUP_IMPORT") != "1" {
		return
	}
	dir := os.Getenv("BOOT_CLEANUP_VM_DIR")
	socket := os.Getenv("BOOT_CLEANUP_IMPORT_SOCKET")
	if socket == "" {
		socket = vmVsockPath(dir) + "_" + strconv.Itoa(ecosystem.GuestImportPort)
	}
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for {
		rec, err := ecosystem.ReadGuestImageRecord(conn)
		if err != nil {
			t.Fatal(err)
		}
		if rec.Type == "end" {
			break
		}
		if rec.Type != "layer" {
			t.Fatalf("unexpected import frame %q", rec.Type)
		}
		if _, err := io.CopyN(io.Discard, conn, rec.Size); err != nil {
			t.Fatal(err)
		}
	}
	// Model a tiny guest-produced photo; the host still treats it as opaque.
	if err := os.WriteFile(filepath.Join(dir, "rootfs.ext4"), []byte("opaque imported photo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ecosystem.WriteGuestImageRecord(conn, ecosystem.GuestImageRecord{Type: "import-done"}); err != nil {
		t.Fatal(err)
	}
	rec, err := ecosystem.ReadGuestImageRecord(conn)
	if err != nil || rec.Type != "photo-taken" {
		t.Fatalf("photo acknowledgement: %+v %v", rec, err)
	}
}

func (f *bootCleanupFixture) coldImport() ecosystem.WireUnitSpec {
	f.t.Helper()
	t := f.t
	t.Setenv("NAOKI_GUEST_IMPORT_ROOT_MB", "64")
	t.Setenv("NAOKI_OCI_CACHE_DIR", filepath.Join(dataDir, "oci-cache"))
	layout := t.TempDir()
	if _, err := buildGuestOCI(strings.NewReader("opaque layer"), layout, v1.Config{Cmd: []string{"/app"}}, 1024); err != nil {
		t.Fatal(err)
	}
	img, err := singleOCILayoutImage(layout)
	if err != nil {
		t.Fatal(err)
	}
	source, err := inspectGuestImage(img)
	if err != nil {
		t.Fatal(err)
	}
	oldResolve := resolveGuestImage
	t.Cleanup(func() { resolveGuestImage = oldResolve })
	resolveGuestImage = func(context.Context, string) (*guestImageSource, error) { return source, nil }
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	block := ownersFIFO(t)
	// Do not export the helper flag in the parent test process.
	ownersScript(t, f.bin, "firecracker", fmt.Sprintf("BOOT_CLEANUP_IMPORT=1 BOOT_CLEANUP_VM_DIR=\"$BOOT_CLEANUP_DATA/vms/cleanup/api\" %q -test.run '^TestBootCleanupImportHelper$'\nprintf x > %q\nread -r line < %q\n", exe, f.ready.Name(), block.Name()))
	return ecosystem.WireUnitSpec{Name: "api", Image: "fixture/image", RootfsSizeMB: 64}
}

func TestBootCleanupColdImport(t *testing.T) {
	for _, success := range []bool{false, true} {
		t.Run(fmt.Sprint(success), func(t *testing.T) {
			f := newBootCleanupFixture(t)
			spec := f.coldImport()
			if success {
				bootReady = func(ctx context.Context, v *vm, _ map[string]string) error { f.observeReady(ctx, v); return nil }
			}
			f.reserve(spec)
			_, err := f.s.bootEnv(context.Background(), f.p, spec)
			if success && err != nil || !success && (err == nil || !strings.Contains(err.Error(), "fixture readiness failure")) {
				t.Fatalf("import boot success=%v: %v", success, err)
			}
			socket := vmVsockPath(filepath.Join(dataDir, "vms", "cleanup", "api")) + "_" + strconv.Itoa(ecosystem.GuestImportPort)
			if _, err := os.Stat(socket); !os.IsNotExist(err) {
				t.Fatalf("import listener survived exit: %v", err)
			}
			source, err := resolveGuestImage(context.Background(), spec.Image)
			if err != nil {
				t.Fatal(err)
			}
			lock := templateLock(guestTemplateRootfsPath(source.digest))
			if !lock.TryLock() {
				t.Fatal("import template lock survived exit")
			}
			lock.Unlock()
			if success {
				v := f.p.vms["api"]
				if v == nil || v.process.stopped || f.contexts[0].Err() != context.Canceled {
					t.Fatal("import success did not transfer ownership and cancel boot context")
				}
				f.s.removeEnvironment(f.p, "api")
			} else {
				f.assertOrder("sessions\n", "process\n", "guest console (untrusted)", "ip:link delete", "tap-dir:api")
			}
			f.assertRestored("api")
		})
	}
}

func TestBootCleanupJailReservation(t *testing.T) {
	f := newBootCleanupFixture(t)
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "1")
	t.Setenv("NAOKI_JAILER_BINARY", filepath.Join(f.bin, "jailer"))
	t.Setenv("NAOKI_JAILER_CHROOT_BASE", filepath.Join(dataDir, "jails"))
	ownersScript(t, f.bin, "jailer", "exit 23\n")
	previous := jailParent
	jailParent = "boot-cleanup-fixture.service/microvms"
	t.Cleanup(func() { jailParent = previous })
	// Fail before staging: the real reservation/cleanup needs neither root
	// ownership changes nor a real cgroup, jailer, or TAP on any platform.
	ownersScript(t, f.bin, "cp", "exit 23\n")
	spec := f.spec("api")
	f.reserve(spec)
	_, err := f.s.bootEnv(context.Background(), f.p, spec)
	if err == nil || !strings.Contains(err.Error(), "sparse rootfs copy") {
		t.Fatalf("did not reach jailed clone: %v", err)
	}
	if jails, err := allJails(); err != nil || len(jails) != 0 {
		t.Fatalf("jail reservation survived abort: %v (%v)", jails, err)
	}
	f.assertRestored("api")
}

func TestBootCleanupJailedReadiness(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("jail staging requires Linux root ownership and cgroup path semantics; VMM and TAP commands are still fakes")
	}
	if os.Geteuid() != 0 {
		t.Skip("jail staging requires root to chown resources to the reserved jail UID")
	}
	f := newBootCleanupFixture(t)
	spec := f.coldImport()
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "1")
	t.Setenv("NAOKI_JAILER_BINARY", filepath.Join(f.bin, "jailer"))
	t.Setenv("NAOKI_JAILER_CHROOT_BASE", filepath.Join(dataDir, "jails"))
	previous := jailParent
	jailParent = "boot-cleanup-fixture.service/microvms"
	t.Cleanup(func() { jailParent = previous })
	for _, path := range []string{filepath.Join(dataDir, "vmlinux"), initramfsPath()} {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
	}
	ownersScript(t, f.bin, "jailer", "exec firecracker\n")
	vmDir := filepath.Join(dataDir, "vms", "cleanup", "api")
	t.Setenv("BOOT_CLEANUP_IMPORT_SOCKET", filepath.Join(dataDir, "jails", "firecracker", jailID(vmDir), "root", "run", vsockSocketName+"_"+strconv.Itoa(ecosystem.GuestImportPort)))
	var jail *vmJail
	bootReady = func(ctx context.Context, v *vm, _ map[string]string) error {
		f.observeReady(ctx, v)
		var err error
		jail, err = readVMJail(v.vmDir)
		if err != nil || jail == nil {
			t.Fatalf("no staged jail: %v", err)
		}
		return errors.New("jailed readiness failure")
	}
	f.reserve(spec)
	_, err := f.s.bootEnv(context.Background(), f.p, spec)
	if err == nil || !strings.Contains(err.Error(), "jailed readiness failure") {
		t.Fatalf("did not reach jailed readiness: %v", err)
	}
	f.assertRestored("api")
	f.assertOrder("sessions\n", "process\n", "guest console (untrusted)", "ip:link delete", "tap-dir:api")
	for _, path := range []string{jail.dir(), jail.recordPath()} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("jail resource survived: %s (%v)", path, err)
		}
	}
}

// Runtime traces above test the resource operations. This complementary guard
// checks deferred *invocations*: watchVMM can cancel the context before the
// deferred cancelBoot, and a successful import already called close in serve.
// Observing Done or a closed listener cannot distinguish those later calls.
func TestBootCleanupDeferredExitOrder(t *testing.T) {
	tree, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body *ast.BlockStmt
	for _, decl := range tree.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "bootEnvWithOverlay" {
			body = fn.Body
		}
	}
	if body == nil {
		t.Fatal("boot function missing")
	}
	var defers [][]string
	var selectorName func(ast.Expr) string
	selectorName = func(expr ast.Expr) string {
		switch expr := expr.(type) {
		case *ast.Ident:
			return expr.Name
		case *ast.SelectorExpr:
			prefix := selectorName(expr.X)
			if prefix != "" {
				return prefix + "." + expr.Sel.Name
			}
		}
		return ""
	}
	for _, stmt := range body.List {
		d, ok := stmt.(*ast.DeferStmt)
		if !ok {
			continue
		}
		var calls []string
		ast.Inspect(d.Call, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = selectorName(fn)
			}
			switch name {
			case "owner.abort", "b.owner.abort", "cancelBoot", "b.cancelBoot", "importing.close", "b.importing.close", "releaseTemplate", "cleanupJail":
				calls = append(calls, strings.TrimPrefix(name, "b."))
			}
			return true
		})
		defers = append(defers, calls)
	}
	var exit []string
	for i := len(defers) - 1; i >= 0; i-- {
		exit = append(exit, defers[i]...)
	}
	// In the original implementation fail/abortNet run before any defer. The
	// refactor moves that same operation to the beginning of the unified defer.
	if len(exit) > 0 && exit[0] == "owner.abort" {
		exit = exit[1:]
	}
	want := []string{"cancelBoot", "importing.close", "releaseTemplate", "cleanupJail"}
	if !reflect.DeepEqual(exit, want) {
		t.Fatalf("deferred exit order = %v, want %v", exit, want)
	}
}
