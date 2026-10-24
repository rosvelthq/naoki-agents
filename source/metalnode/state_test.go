package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRuntimeStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	exp := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	st := durableState{
		Version: runtimeStateVersion,
		Projects: map[string]durableProject{
			"job-1": {
				JobID:       "job-1",
				Bridge:      "br-nabc",
				Gateway:     "10.57.3.1",
				SubnetOctet: 3,
				NextPodHost: 4,
				ExpiresAt:   &exp,
				VMs: map[string]durableVM{
					"api": {
						ControlTransport: controlVsock,
						Name:             "api",
						Tap:              "ntabcdef01",
						PodIP:            "10.57.3.2",
						FcPID:            4242,
						VmDir:            "/var/lib/naoki/vms/job-1/api",
						Rootfs:           "/var/lib/naoki/vms/job-1/api/rootfs.ext4",
						Image:            "example/api:latest",
						ContainerPorts:   []int{8080},
						PublishedPorts:   []int{18001},
					},
				},
			},
		},
	}
	if err := writeRuntimeState(path, st); err != nil {
		t.Fatal(err)
	}
	got, err := loadRuntimeState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != runtimeStateVersion {
		t.Fatalf("version=%d", got.Version)
	}
	p := got.Projects["job-1"]
	if p.Bridge != "br-nabc" || p.SubnetOctet != 3 || p.NextPodHost != 4 {
		t.Fatalf("project: %+v", p)
	}
	vm := p.VMs["api"]
	if vm.ControlTransport != controlVsock || vm.PodIP != "10.57.3.2" || vm.FcPID != 4242 || len(vm.PublishedPorts) != 1 {
		t.Fatalf("vm: %+v", vm)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	proj := probe["projects"].(map[string]any)["job-1"].(map[string]any)
	vmJSON := proj["vms"].(map[string]any)["api"].(map[string]any)
	if _, ok := vmJSON["env"]; ok {
		t.Fatal("durable VM JSON must not include env secrets")
	}
}

func TestLoadRuntimeStateMissingIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	st, err := loadRuntimeState(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Projects) != 0 {
		t.Fatalf("expected empty projects, got %#v", st.Projects)
	}
}

func TestSnapshotDurableProjectOmitsEnv(t *testing.T) {
	p := &project{
		jobID:       "job-1",
		bridge:      "br-n1",
		gateway:     "10.57.1.1",
		subnetOctet: 1,
		nextPodHost: 3,
		vms: map[string]*vm{
			"web": {
				controlTransport: controlVsock,
				name:             "web",
				tap:              "ntaaaaaaaa",
				podIP:            "10.57.1.2",
				fcPID:            99,
				env:              map[string]string{"SECRET": "nope"},
				containerPorts:   []int{80},
				publishedPorts:   []int{18010},
			},
		},
	}
	dp := snapshotDurableProject(p)
	raw, err := json.Marshal(dp)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "nope") {
		t.Fatalf("snapshot leaked env: %s", raw)
	}
	if dp.VMs["web"].ControlTransport != controlVsock || dp.VMs["web"].PodIP != "10.57.1.2" {
		t.Fatalf("vm snapshot: %+v", dp.VMs["web"])
	}
}

func TestCLIReadOnlyCommands(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	t.Setenv("NAOKI_METALNODE_STATE", path)
	st := durableState{
		Version: runtimeStateVersion,
		Projects: map[string]durableProject{
			"p1": {
				JobID:       "p1",
				Bridge:      "br-n1",
				SubnetOctet: 1,
				VMs: map[string]durableVM{
					"api": {Name: "api", PodIP: "10.57.1.2", Tap: "nt1", FcPID: 1},
				},
			},
		},
	}
	if err := writeRuntimeState(path, st); err != nil {
		t.Fatal(err)
	}
	if code := runCLI([]string{"list"}); code != 0 {
		t.Fatalf("list exit=%d", code)
	}
	if code := runCLI([]string{"status"}); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	if code := runCLI([]string{"version"}); code != 0 {
		t.Fatalf("version exit=%d", code)
	}
	if code := runCLI(nil); code != 2 {
		t.Fatalf("bare nknode exit=%d want 2", code)
	}
}

func TestReclaimPublishPortRangeExceptKeepsReserved(t *testing.T) {
	// Isolate process discovery; this test covers only reservation bookkeeping.
	oldList := listProcPIDs
	t.Cleanup(func() { listProcPIDs = oldList })
	listProcPIDs = func() ([]int, error) { return nil, nil }
	portMu.Lock()
	usedPorts = map[int]bool{portMin: true, portMin + 1: true}
	portMu.Unlock()
	t.Cleanup(func() {
		portMu.Lock()
		usedPorts = map[int]bool{}
		portMu.Unlock()
	})
	reclaimPublishPortRangeExcept(map[int]struct{}{portMin: {}})
	portMu.Lock()
	defer portMu.Unlock()
	if !usedPorts[portMin] {
		t.Fatal("kept port was released")
	}
	if usedPorts[portMin+1] {
		t.Fatal("non-kept port should be released from usedPorts")
	}
}
