package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFirecrackerCmdlineMatch(t *testing.T) {
	vmDir := "/var/lib/naoki/vms/job-1/api"
	cases := []struct {
		cmdline string
		vmDir   string
		want    bool
	}{
		{"firecracker\x00--config-file\x00" + vmDir + "/config.json", vmDir, true},
		{"/usr/bin/firecracker --api-sock " + vmDir + "/firecracker.sock", vmDir, true},
		{"nginx\x00-c\x00/etc/nginx.conf", vmDir, false},
		{"firecracker\x00--config-file\x00/other/vms/x/config.json", vmDir, false},
		{"Firecracker --config-file " + vmDir + "/config.json", "", true},
	}
	for _, tc := range cases {
		if got := firecrackerCmdlineMatch(tc.cmdline, tc.vmDir); got != tc.want {
			t.Fatalf("cmdline=%q vmDir=%q got=%v want=%v", tc.cmdline, tc.vmDir, got, tc.want)
		}
	}
}

func TestParseBootIP(t *testing.T) {
	pod, gw := parseBootIP("console=ttyS0 reboot=k ip=10.57.3.2::10.57.3.1:255.255.255.0 init=/sbin/init")
	if pod != "10.57.3.2" || gw != "10.57.3.1" {
		t.Fatalf("pod=%q gw=%q", pod, gw)
	}
	pod, gw = parseBootIP("keep_bootcon console=ttyS0 ip=10.57.1.5::10.57.1.1:255.255.255.0")
	if pod != "10.57.1.5" || gw != "10.57.1.1" {
		t.Fatalf("pod=%q gw=%q", pod, gw)
	}
}

func TestParseFCConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := map[string]any{
		"boot-source": map[string]any{
			"boot_args": "ip=10.57.4.2::10.57.4.1:255.255.255.0",
		},
		"network-interfaces": []any{
			map[string]any{"host_dev_name": "ntabcdef01"},
		},
		"drives": []any{
			map[string]any{"drive_id": "rootfs", "path_on_host": filepath.Join(dir, "rootfs.ext4")},
		},
	}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	tap, pod, gw, rootfs, err := parseFCConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if tap != "ntabcdef01" || pod != "10.57.4.2" || gw != "10.57.4.1" {
		t.Fatalf("tap=%q pod=%q gw=%q", tap, pod, gw)
	}
	if rootfs != filepath.Join(dir, "rootfs.ext4") {
		t.Fatalf("rootfs=%q", rootfs)
	}
}

func TestDiscoverLiveVMs(t *testing.T) {
	root := t.TempDir()
	vmDir := filepath.Join(root, "job-a", "api")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(vmDir, "config.json")
	cfg := map[string]any{
		"boot-source": map[string]any{
			"boot_args": "ip=10.57.9.2::10.57.9.1:255.255.255.0",
		},
		"network-interfaces": []any{
			map[string]any{"host_dev_name": "nt11111111"},
		},
		"drives": []any{
			map[string]any{"drive_id": "rootfs", "path_on_host": filepath.Join(vmDir, "rootfs.ext4")},
		},
	}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(cfgPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	oldList := listProcPIDs
	oldRead := readCmdline
	oldBridge := bridgeMasterOfTap
	oldLink := checkLinkExists
	t.Cleanup(func() {
		listProcPIDs = oldList
		readCmdline = oldRead
		bridgeMasterOfTap = oldBridge
		checkLinkExists = oldLink
	})

	pid := os.Getpid()
	listProcPIDs = func() ([]int, error) { return []int{pid}, nil }
	readCmdline = func(p int) (string, error) {
		if p != pid {
			return "", os.ErrNotExist
		}
		return "firecracker\x00--config-file\x00" + cfgPath, nil
	}
	bridgeMasterOfTap = func(tap string) string {
		if tap == "nt11111111" {
			return "br-ntest"
		}
		return ""
	}
	checkLinkExists = func(name string) bool {
		return name == "nt11111111" || name == "br-ntest"
	}

	got, err := discoverLiveVMs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("discovered=%d want 1: %+v", len(got), got)
	}
	if got[0].JobID != "job-a" || got[0].Name != "api" || got[0].PodIP != "10.57.9.2" {
		t.Fatalf("%+v", got[0])
	}
	if got[0].FcPID != pid || got[0].Bridge != "br-ntest" {
		t.Fatalf("%+v", got[0])
	}
	if got[0].ControlTransport != "" {
		t.Fatal("legacy VM marked vsock")
	}
	cfg["vsock"] = vsockConfig(vmDir)
	if err := writeJSONFile(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	got, err = discoverLiveVMs(root)
	if err != nil || len(got) != 1 || got[0].ControlTransport != controlVsock {
		t.Fatalf("vsock discovery: %+v %v", got, err)
	}

}

func TestBuildFromLiveWithOverlayEmptyGate(t *testing.T) {
	live := []liveVM{{
		JobID:   "orphan-job",
		Name:    "web",
		VmDir:   "/var/lib/naoki/vms/orphan-job/web",
		Tap:     "ntaaaaaaaa",
		PodIP:   "10.57.2.2",
		Gateway: "10.57.2.1",
		FcPID:   99,
		Bridge:  "br-norphan",
	}}
	st := buildFromLiveWithOverlay(live, emptyDurableState())
	p, ok := st.Projects["orphan-job"]
	if !ok {
		t.Fatalf("missing live project: %#v", st.Projects)
	}
	if p.Bridge != "br-norphan" || p.SubnetOctet != 2 {
		t.Fatalf("%+v", p)
	}
	if p.VMs["web"].PodIP != "10.57.2.2" || p.VMs["web"].FcPID != 99 {
		t.Fatalf("%+v", p.VMs["web"])
	}
}

func TestBuildFromLiveOverlayAppliesGateMetadata(t *testing.T) {
	exp := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	gate := durableState{
		Version: runtimeStateVersion,
		Projects: map[string]durableProject{
			"real-project-id": {
				JobID:       "real-project-id",
				Bridge:      "br-n1",
				Gateway:     "10.57.1.1",
				SubnetOctet: 1,
				ExpiresAt:   &exp,
				VMs: map[string]durableVM{
					"api": {
						Name:           "api",
						Tap:            "ntbbbbbbbb",
						PodIP:          "10.57.1.2",
						FcPID:          1, // stale — must not win over live
						VmDir:          "/var/lib/naoki/vms/real-project-id/api",
						Image:          "ex/api:1",
						PublishedPorts: []int{18001},
						ContainerPorts: []int{8080},
					},
				},
			},
		},
	}
	live := []liveVM{{
		JobID:   "real-project-id",
		Name:    "api",
		VmDir:   "/var/lib/naoki/vms/real-project-id/api",
		Tap:     "ntbbbbbbbb",
		PodIP:   "10.57.1.2",
		Gateway: "10.57.1.1",
		FcPID:   4242,
		Bridge:  "br-n1",
	}}
	merged := buildFromLiveWithOverlay(live, gate)
	p := merged.Projects["real-project-id"]
	if p.VMs["api"].FcPID != 4242 {
		t.Fatalf("live PID must win: %+v", p.VMs["api"])
	}
	if p.VMs["api"].Image != "ex/api:1" || len(p.VMs["api"].PublishedPorts) != 1 {
		t.Fatalf("gate metadata lost: %+v", p.VMs["api"])
	}
	if p.ExpiresAt == nil || !p.ExpiresAt.Equal(exp) {
		t.Fatalf("TTL overlay lost: %+v", p.ExpiresAt)
	}
}

func TestBuildFromLiveIgnoresGateOnlyProject(t *testing.T) {
	gate := durableState{
		Version: runtimeStateVersion,
		Projects: map[string]durableProject{
			"ghost": {
				JobID:       "ghost",
				Bridge:      "br-nghost",
				SubnetOctet: 7,
				VMs: map[string]durableVM{
					"api": {Name: "api", FcPID: 1, PodIP: "10.57.7.2", Tap: "ntghost000", VmDir: "/x/ghost/api"},
				},
			},
		},
	}
	merged := buildFromLiveWithOverlay(nil, gate)
	if len(merged.Projects) != 0 {
		t.Fatalf("JSON alone must not create runtime: %#v", merged.Projects)
	}
}

func TestIsFirecrackerPIDRejectsForeign(t *testing.T) {
	oldRead := readCmdline
	t.Cleanup(func() { readCmdline = oldRead })
	pid := os.Getpid()
	readCmdline = func(p int) (string, error) {
		return "sshd\x00-D", nil
	}
	if isFirecrackerPID(pid, "/var/lib/naoki/vms/x/y") {
		t.Fatal("foreign process accepted as firecracker")
	}
	readCmdline = func(p int) (string, error) {
		return "firecracker\x00--config-file\x00/var/lib/naoki/vms/x/y/config.json", nil
	}
	if !isFirecrackerPID(pid, "/var/lib/naoki/vms/x/y") {
		t.Fatal("firecracker rejected")
	}
}

func TestSkipOrphanGCOnlyOnDiscoveryFailure(t *testing.T) {
	if !shouldSkipOrphanGC(os.ErrInvalid) {
		t.Fatal("discovery error must skip orphan GC")
	}
	if shouldSkipOrphanGC(nil) {
		t.Fatal("successful discovery must allow orphan GC")
	}
}

func TestCleanupDurableVMDoesNotKillForeignPID(t *testing.T) {
	oldRead := readCmdline
	t.Cleanup(func() { readCmdline = oldRead })
	pid := os.Getpid()
	readCmdline = func(p int) (string, error) { return "bash\x00", nil }
	// Must not kill this process — cleanupDurableVMResources checks isFirecrackerPID.
	cleanupDurableVMResources(durableVM{
		FcPID: pid,
		VmDir: t.TempDir(),
		Tap:   "", // skip teardownTap
	})
	// If we got here alive, foreign PID was spared.
}

func TestPortForwardOwnedRequiresSocatNeedle(t *testing.T) {
	oldOwns := ownsForwardListener
	t.Cleanup(func() { ownsForwardListener = oldOwns })
	ownsForwardListener = func(int, int) bool { return true }
	oldList := listProcPIDs
	oldRead := readCmdline
	t.Cleanup(func() {
		listProcPIDs = oldList
		readCmdline = oldRead
	})
	pid := os.Getpid()
	listProcPIDs = func() ([]int, error) { return []int{pid}, nil }
	readCmdline = func(p int) (string, error) {
		return "nginx\x00", nil
	}
	if f := adoptPortForward(18001, "10.57.1.2", 8080); f != nil {
		for _, ref := range f.processes {
			ref.release()
		}
		t.Fatal("nginx must not count as owned forward")
	}
	readCmdline = func(p int) (string, error) {
		return "socat\x00TCP-LISTEN:18001,fork\x00TCP:10.57.1.2:8080", nil
	}
	f := adoptPortForward(18001, "10.57.1.2", 8080)
	if f == nil {
		t.Fatal("socat forward not recognized")
	}
	for _, ref := range f.processes {
		ref.release()
	}
}
