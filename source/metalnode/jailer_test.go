package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func jailTestData(t *testing.T) jailConfig {
	t.Helper()
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	return jailConfig{Binary: "jailer", Base: filepath.Join(dataDir, "jailer"), UIDMin: 200000, UIDCount: 10000}
}

func jailTestReservation(t *testing.T, c jailConfig, name string) *vmJail {
	t.Helper()
	j, err := reserveJail(filepath.Join(dataDir, "vms", "job", name), c, "/usr/local/bin/firecracker", "system.slice/nknode.service/microvms")
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJailArguments(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "api")
	got, err := jailArgs(j, 2, 512)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--id", j.ID, "--exec-file", "/usr/local/bin/firecracker", "--uid", "200000", "--gid", "200000", "--chroot-base-dir", c.Base, "--cgroup-version", "2", "--parent-cgroup", "system.slice/nknode.service/microvms", "--cgroup", "cpu.max=200000 100000", "--cgroup", "memory.max=671088640", "--cgroup", "memory.swap.max=0", "--", "--api-sock", "/run/firecracker.sock", "--config-file", "/resources/config.json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args=%q want=%q", got, want)
	}
}

func TestJailLimits(t *testing.T) {
	for _, tc := range []struct {
		cpu, mem int
		want     []string
	}{
		{1, 512, []string{"cpu.max=100000 100000", "memory.max=671088640", "memory.swap.max=0"}},
		{4, 2048, []string{"cpu.max=400000 100000", "memory.max=2684354560", "memory.swap.max=0"}},
		{1, 128, []string{"cpu.max=100000 100000", "memory.max=268435456", "memory.swap.max=0"}},
	} {
		got, err := jailLimits(tc.cpu, tc.mem)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("limits(%d,%d)=%v,%v", tc.cpu, tc.mem, got, err)
		}
	}
	for _, tc := range [][2]int{{0, 512}, {-1, 512}, {33, 512}, {1, 0}, {1, -1}, {1, int(^uint(0) >> 1)}} {
		if _, err := jailLimits(tc[0], tc[1]); err == nil {
			t.Fatalf("accepted %v", tc)
		}
	}
}

func TestJailPathsAndConfig(t *testing.T) {
	jailTestData(t)
	dir := filepath.Join(dataDir, "vms", "job", "api")
	for _, name := range []string{"rootfs.ext4", "ephemeral-0.ext4", "config.json"} {
		got, err := inJailResource(dir, filepath.Join(dir, name))
		if err != nil || got != "/resources/"+name {
			t.Fatalf("path=%s err=%v", got, err)
		}
	}
	for _, path := range []string{filepath.Join(dir, "..", "rootfs.ext4"), filepath.Join(dir, "sub", "rootfs.ext4"), filepath.Join(dir, "secret"), dir} {
		if _, err := inJailResource(dir, path); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
	cfg := map[string]any{
		"boot-source": map[string]any{"kernel_image_path": filepath.Join(dataDir, "vmlinux"), "boot_args": "unchanged"},
		"drives":      []any{map[string]any{"path_on_host": filepath.Join(dir, "rootfs.ext4"), "is_read_only": false}, map[string]any{"path_on_host": filepath.Join(dir, "ephemeral-0.ext4")}},
	}
	if err := translateJailConfig(cfg, dir); err != nil {
		t.Fatal(err)
	}
	if got := cfg["boot-source"].(map[string]any); got["kernel_image_path"] != "/resources/vmlinux" || got["boot_args"] != "unchanged" {
		t.Fatal(got)
	}
	for i, name := range []string{"rootfs.ext4", "ephemeral-0.ext4"} {
		if got := cfg["drives"].([]any)[i].(map[string]any)["path_on_host"]; got != "/resources/"+name {
			t.Fatal(got)
		}
	}
}

func TestJailUIDAllocationAndCollision(t *testing.T) {
	existing := []*vmJail{{ID: "one", UID: 200000, GID: 200000}, {ID: "two", UID: 200002, GID: 200002}}
	if uid, err := allocateJailUID(200000, 3, existing); err != nil || uid != 200001 {
		t.Fatalf("%d %v", uid, err)
	}
	if _, err := allocateJailUID(200000, 1, existing); err == nil {
		t.Fatal("exhaustion accepted")
	}
	existing = append(existing, &vmJail{ID: "collision", UID: 200000, GID: 200000})
	if _, err := allocateJailUID(200000, 5, existing); err == nil {
		t.Fatal("collision accepted")
	}
	for _, tc := range [][2]int{{0, 2}, {1, 0}, {-1, 2}, {2147483647, 2}} {
		if _, err := allocateJailUID(tc[0], tc[1], nil); err == nil {
			t.Fatal("invalid range accepted")
		}
	}
}

func TestJailReservationsConcurrentAndPersisted(t *testing.T) {
	c := jailTestData(t)
	var wg sync.WaitGroup
	results := make(chan *vmJail, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			j, err := reserveJail(filepath.Join(dataDir, "vms", "job", fmt.Sprint(i)), c, "/usr/bin/firecracker", "system.slice/nknode.service/microvms")
			if err != nil {
				t.Error(err)
				return
			}
			results <- j
		}(i)
	}
	wg.Wait()
	close(results)
	seen := map[int]bool{}
	for j := range results {
		if seen[j.UID] {
			t.Fatal("UID reused")
		}
		seen[j.UID] = true
		loaded, err := readVMJail(j.VMDir)
		if err != nil || !reflect.DeepEqual(j, loaded) {
			t.Fatalf("reservation lost: %v %v", loaded, err)
		}
		if _, err := reserveJail(j.VMDir, c, j.ExecFile, j.ParentCgroup); err == nil {
			t.Fatal("ID reused")
		}
	}
	if len(seen) != 20 {
		t.Fatalf("only %d reservations", len(seen))
	}
	// UID range changes do not change the identity of an existing VM.
	c.UIDMin = 300000
	j := jailTestReservation(t, c, "after-restart")
	if j.UID != 300000 {
		t.Fatal(j.UID)
	}
}

func TestJailerFlagOffParity(t *testing.T) {
	jailTestData(t)
	t.Setenv("NAOKI_JAILER_UID_MIN", "invalid")
	t.Setenv("NAOKI_JAILER_BINARY", "/does/not/exist")
	for _, flag := range []string{"", "0", "false", "TRUE", "yes"} {
		t.Setenv("NAOKI_FIRECRACKER_JAILER", flag)
		j, _, err := prepareVMJail("/does/not/exist", 0, 0)
		if err != nil || j != nil {
			t.Fatalf("flag %q attempted jail setup: %v", flag, err)
		}
	}
	for _, flag := range []string{"1", "true"} {
		t.Setenv("NAOKI_FIRECRACKER_JAILER", flag)
		if !jailerEnabled() {
			t.Fatal(flag)
		}
	}
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "0")
	bin := t.TempDir()
	capture := filepath.Join(bin, "argv")
	writeTestFile(t, filepath.Join(bin, "firecracker"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$FC_CAPTURE\"\nexec sleep 60\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FC_CAPTURE", capture)
	sock, cfg := filepath.Join(bin, "firecracker.sock"), filepath.Join(bin, "config.json")
	writeTestFile(t, sock, "stale socket", 0o600)
	pid, err := startFirecracker(sock, cfg, &guestConsole{})
	if err != nil {
		t.Fatal(err)
	}
	defer stopFirecracker(pid)
	var raw []byte
	// Generous: a fresh script's first exec waits on the OS's malware
	// assessment on macOS, seconds under load. Success breaks out early.
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		raw, err = os.ReadFile(capture)
		if err == nil && len(raw) > 0 {
			break
		}
	}
	if string(raw) != "--api-sock\n"+sock+"\n--config-file\n"+cfg+"\n" {
		t.Fatalf("legacy argv changed: %q", raw)
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatal("stale socket not removed")
	}
	if _, err := os.Stat(jailRegistry()); !os.IsNotExist(err) {
		t.Fatal("flag off wrote jail state")
	}
}

func TestJailStagingHardLinksAndCleanup(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "api")
	// Filesystem staging can be exercised unprivileged on macOS using our UID.
	j.UID, j.GID = os.Getuid(), os.Getgid()
	if err := os.MkdirAll(j.VMDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(j.VMDir, "rootfs.ext4")
	writeTestFile(t, src, "disk", 0o644)
	if err := stageJail(j, []string{src}); err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(vmVsockPath(j.VMDir))
	if err != nil || target != filepath.Join(j.root(), jailVsockPath) {
		t.Fatalf("vsock host path: %q %v", target, err)
	}
	run, err := os.Stat(filepath.Join(j.root(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	owner := run.Sys().(*syscall.Stat_t)
	if int(owner.Uid) != j.UID || int(owner.Gid) != j.GID || run.Mode().Perm() != 0o700 {
		t.Fatal("vsock directory is not private to jailed VMM")
	}
	dst := filepath.Join(j.root(), "resources", "rootfs.ext4")
	a, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) || b.Mode().Perm() != 0o600 {
		t.Fatal("writable disk is not a private hard link")
	}
	if err := stageJail(j, []string{src}); err == nil {
		t.Fatal("existing jail reused")
	}
	// Restore persisted identity for cleanup validation. No cgroup exists locally.
	j.UID, j.GID = c.UIDMin, c.UIDMin
	if err := removeJail(j); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{j.dir(), j.recordPath()} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("left %s", path)
		}
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("jail cleanup removed host disk")
	}
	if err := removeJail(j); err != nil {
		t.Fatal("cleanup not idempotent", err)
	}
	reused := jailTestReservation(t, c, "other")
	if reused.UID != c.UIDMin {
		t.Fatal("UID not released")
	}
}

func TestJailCgroupParent(t *testing.T) {
	got, err := jailServiceCgroup("0::/system.slice/nknode.service/supervisor\n")
	if err != nil || got != "system.slice/nknode.service" {
		t.Fatalf("%s %v", got, err)
	}
	for _, raw := range []string{"0::/\n", "0::/system.slice/nknode.service\n", "1:cpu:/system.slice/nknode.service/supervisor\n", "0::/../../nknode.service/supervisor\n"} {
		if _, err := jailServiceCgroup(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	root := t.TempDir()
	dir := filepath.Join(root, got)
	if err := os.MkdirAll(filepath.Join(dir, "supervisor"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "cgroup.procs"), "", 0o644)
	if err := prepareJailSubtree(root, got); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "cgroup.subtree_control"), filepath.Join(dir, "microvms", "cgroup.subtree_control")} {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != "+cpu +memory" {
			t.Fatalf("%q %v", raw, err)
		}
	}
	writeTestFile(t, filepath.Join(dir, "cgroup.procs"), "1234\n", 0o644)
	if err := prepareJailSubtree(root, got); err == nil {
		t.Fatal("persistently occupied parent accepted")
	}
}

func TestDiscoverMixedJailedAndLegacyVMs(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "jailed")
	legacyDir := filepath.Join(dataDir, "vms", "job", "legacy")
	for _, dir := range []string{j.VMDir, legacyDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		disk := filepath.Join(dir, "rootfs.ext4")
		if dir == j.VMDir {
			disk = "/resources/rootfs.ext4"
		}
		cfg := map[string]any{"boot-source": map[string]any{"boot_args": "ip=10.57.9.2::10.57.9.1:255.255.255.0"}, "network-interfaces": []any{map[string]any{"host_dev_name": "nt11111111"}}, "drives": []any{map[string]any{"drive_id": "rootfs", "path_on_host": disk}}}
		if dir == j.VMDir {
			cfg["vsock"] = map[string]any{"guest_cid": guestCID, "uds_path": jailVsockPath}
		}
		if err := writeJSONFile(filepath.Join(dir, "config.json"), cfg); err != nil {
			t.Fatal(err)
		}
	}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	jailedPID, legacyPID := os.Getpid(), child.Process.Pid
	oldList, oldRead, oldProc, oldLink, oldBridge, oldIdentity := listProcPIDs, readCmdline, readJailProcess, checkLinkExists, bridgeMasterOfTap, dirIdentity
	t.Cleanup(func() {
		listProcPIDs, readCmdline, readJailProcess, checkLinkExists, bridgeMasterOfTap, dirIdentity = oldList, oldRead, oldProc, oldLink, oldBridge, oldIdentity
	})
	listProcPIDs = func() ([]int, error) { return []int{jailedPID, legacyPID}, nil }
	cmdline := "./firecracker\x00--id\x00" + j.ID + "\x00--config-file\x00/resources/config.json\x00"
	readCmdline = func(pid int) (string, error) {
		if pid == jailedPID {
			return cmdline, nil
		}
		return "firecracker\x00--config-file\x00" + filepath.Join(legacyDir, "config.json"), nil
	}
	identity := jailProcess{Root: j.root(), UID: j.UID, GID: j.GID, Cgroup: filepath.Join(j.ParentCgroup, j.ID)}
	readJailProcess = func(pid int) (jailProcess, error) { return identity, nil }
	dirIdentity = func(path string) (string, error) { return path, nil }
	checkLinkExists = func(string) bool { return true }
	bridgeMasterOfTap = func(string) string { return "br-njob" }
	// Adoption does not depend on today's flag, base, or configured UID range.
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "0")
	t.Setenv("NAOKI_JAILER_CHROOT_BASE", "/changed")
	live, err := discoverLiveVMs(filepath.Join(dataDir, "vms"))
	if err != nil || len(live) != 2 {
		t.Fatalf("%+v %v", live, err)
	}
	merged := buildFromLiveWithOverlay(live, emptyDurableState())
	dvm := merged.Projects["job"].VMs["jailed"]
	if !reflect.DeepEqual(dvm.Jail, j) || dvm.Rootfs != filepath.Join(j.VMDir, "rootfs.ext4") || dvm.ControlTransport != controlVsock {
		t.Fatalf("%+v", dvm)
	}
	if legacy := merged.Projects["job"].VMs["legacy"]; legacy.Jail != nil || legacy.ControlTransport != "" {
		t.Fatal("legacy marked jailed")
	}
	if !isFirecrackerPID(jailedPID, j.VMDir) || isFirecrackerPID(jailedPID, legacyDir) {
		t.Fatal("PID identity mismatch")
	}
	// Credentials and proc root matter even when cmdline has the expected ID.
	identity.UID++
	if isFirecrackerPID(jailedPID, j.VMDir) {
		t.Fatal("foreign UID accepted")
	}
	if _, err := discoverLiveVMs(filepath.Join(dataDir, "vms")); err == nil {
		t.Fatal("ambiguous live jail treated as dead")
	}
	identity.UID--
	identity.Root = "/"
	if isFirecrackerPID(jailedPID, j.VMDir) {
		t.Fatal("host root accepted")
	}
	identity.Root = j.root()
	// A config/state-only reservation does not resurrect a dead VM.
	readCmdline = func(int) (string, error) { return "sleep\x0060", nil }
	live, err = discoverLiveVMs(filepath.Join(dataDir, "vms"))
	if err != nil || len(live) != 0 {
		t.Fatalf("%+v %v", live, err)
	}
	gcOrphanJails(map[string]struct{}{})
	if _, err := os.Stat(j.recordPath()); !os.IsNotExist(err) {
		t.Fatal("orphan reservation retained")
	}
}

func TestJailMalformedReservationFailsClosed(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "api")
	writeTestFile(t, j.recordPath(), "{broken", 0o600)
	if _, err := discoverLiveVMs(filepath.Join(dataDir, "vms")); err == nil {
		t.Fatal("corrupt reservation ignored")
	}
	if _, err := reserveJail(filepath.Join(dataDir, "vms", "job", "other"), c, j.ExecFile, j.ParentCgroup); err == nil {
		t.Fatal("allocation after corrupt reservation")
	}
}

func TestJailConfigValidation(t *testing.T) {
	jailTestData(t)
	for _, key := range []string{"NAOKI_JAILER_UID_MIN", "NAOKI_JAILER_UID_COUNT", "NAOKI_JAILER_CHROOT_BASE", "NAOKI_JAILER_BINARY"} {
		t.Setenv(key, "")
	}
	c, err := jailerConfig()
	if err != nil || c.UIDMin != 200000 || c.UIDCount != 10000 || c.Base != filepath.Join(dataDir, "jailer") {
		t.Fatalf("%+v %v", c, err)
	}
	for _, value := range []string{"0", "-1", "nope"} {
		t.Setenv("NAOKI_JAILER_UID_MIN", value)
		if _, err := jailerConfig(); err == nil {
			t.Fatal(value)
		}
	}
	t.Setenv("NAOKI_JAILER_UID_MIN", "200000")
	for _, value := range []string{"/", "relative"} {
		t.Setenv("NAOKI_JAILER_CHROOT_BASE", value)
		if _, err := jailerConfig(); err == nil {
			t.Fatal(value)
		}
	}
	if strings.Contains(jailID("/vm/a"), "/") || jailID("/vm/a") == jailID("/vm/b") {
		t.Fatal("bad ID")
	}
}

func TestOwnedTapCreationAndFailureCleanup(t *testing.T) {
	bin := t.TempDir()
	capture := filepath.Join(bin, "calls")
	writeTestFile(t, filepath.Join(bin, "sudo"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$NET_CAPTURE\"\ncase \"$*\" in \"$NET_FAIL\") exit 1;; esac\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("NET_CAPTURE", capture)
	for _, tc := range []struct {
		fail string
		want []string
	}{
		{"", []string{"ip tuntap add nt12345678 mode tap user 200000", "ip link set nt12345678 master br-njob", "ip link set nt12345678 up"}},
		{"ip tuntap add nt12345678 mode tap user 200000", []string{"ip tuntap add nt12345678 mode tap user 200000"}},
		{"ip link set nt12345678 master br-njob", []string{"ip tuntap add nt12345678 mode tap user 200000", "ip link set nt12345678 master br-njob", "ip link delete nt12345678"}},
	} {
		t.Setenv("NET_FAIL", tc.fail)
		if err := os.WriteFile(capture, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		err := attachOwnedTapToBridge(context.Background(), "nt12345678", "br-njob", 200000)
		if (err != nil) != (tc.fail != "") {
			t.Fatalf("unexpected error: %v", err)
		}
		raw, err := os.ReadFile(capture)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Split(strings.TrimSpace(string(raw)), "\n"); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q want %q", got, tc.want)
		}
	}
}

func TestReconcilePreservesStateOnJailDiscoveryFailure(t *testing.T) {
	c := jailTestData(t)
	j := jailTestReservation(t, c, "api")
	writeTestFile(t, j.recordPath(), "invalid", 0o600)
	state := filepath.Join(dataDir, "state.json")
	t.Setenv("NAOKI_METALNODE_STATE", state)
	writeTestFile(t, state, "preserve this state", 0o600)
	s := &server{}
	if err := s.reconcileRuntime(); err == nil {
		t.Fatal("ambiguous discovery accepted")
	}
	raw, err := os.ReadFile(state)
	if err != nil || string(raw) != "preserve this state" {
		t.Fatal("state overwritten", err)
	}
}

func TestDirIdentityFollowsLinksAndDistinguishesDirs(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	link := filepath.Join(t.TempDir(), "root")
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	ia, err := dirIdentity(a)
	if err != nil {
		t.Fatal(err)
	}
	il, err := dirIdentity(link)
	if err != nil || il != ia {
		t.Fatalf("link identity %q %v, want %q", il, err, ia)
	}
	if ib, err := dirIdentity(b); err != nil || ib == ia {
		t.Fatalf("distinct dirs share identity %q %v", ib, err)
	}
}
