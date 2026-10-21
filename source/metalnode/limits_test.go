package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

func fakeHostRAM() (uint64, error) { return 128 << 30, nil }
func fakeNodeFilesystem(string) (nodeFilesystem, error) {
	return nodeFilesystem{total: 1 << 40, free: 1 << 40, inodes: 10000, freeInodes: 10000}, nil
}

func limitsServer() *server {
	return &server{projects: map[string]*project{}, imageBuilds: map[string]*pendingImageBuild{}, hostRAM: fakeHostRAM, statFilesystem: fakeNodeFilesystem}
}

func isolateLimits(t *testing.T) {
	t.Helper()
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	for _, key := range []string{"NAOKI_NODE_MAX_VMS", "NAOKI_NODE_MEMORY_BUDGET_PCT", "NAOKI_NODE_DISK_BUDGET_PCT", "NAOKI_ROOTFS_SIZE_MB", "NAOKI_EPHEMERAL_MOUNT_SIZE_MB", "NAOKI_NODE_BUILD_MAX_BYTES", "NAOKI_NODE_BUILD_MAX_FILES", "NAOKI_NODE_PENDING_BUILD_TTL"} {
		t.Setenv(key, "")
	}
}

func TestAdmissionLimits(t *testing.T) {
	isolateLimits(t)
	unit := ecosystem.WireUnitSpec{Name: "vm", Memory: 1 << 30, RootfsSizeMB: 8192}
	cost := requestedResources(unit)
	if tiny := requestedResources(ecosystem.WireUnitSpec{Memory: 1}); tiny.memory != 512<<20+vmOverheadBytes {
		t.Fatal("sub-MiB request bypassed boot default memory")
	}
	if cost.vms != 1 || cost.memory != 1<<30+vmOverheadBytes || cost.disk != ephemeralEstimateBytes {
		t.Fatalf("cost=%+v", cost)
	}
	for _, tc := range []struct {
		name  string
		setup func(*server)
		want  string
	}{
		{"VMs", func(s *server) {
			t.Setenv("NAOKI_NODE_MAX_VMS", "1")
			s.projects["old"] = &project{vms: map[string]*vm{"old": {resources: cost}}}
		}, "VM limit"},
		{"memory", func(s *server) { s.hostRAM = func() (uint64, error) { return 1 << 30, nil } }, "memory budget"},
		{"disk", func(s *server) {
			s.statFilesystem = func(string) (nodeFilesystem, error) {
				return nodeFilesystem{total: cost.disk, free: cost.disk, inodes: 100, freeInodes: 100}, nil
			}
		}, "disk budget"},
		{"inodes", func(s *server) {
			s.statFilesystem = func(string) (nodeFilesystem, error) {
				return nodeFilesystem{total: 1 << 40, free: 1 << 40, inodes: 100, freeInodes: 4}, nil
			}
		}, "free inodes"},
		{"RAM unavailable", func(s *server) { s.hostRAM = func() (uint64, error) { return 0, errors.New("unavailable") } }, "cannot measure host memory"},
		{"statfs unavailable", func(s *server) {
			s.statFilesystem = func(string) (nodeFilesystem, error) { return nodeFilesystem{}, errors.New("unavailable") }
		}, "cannot measure data filesystem"},
		{"physical disk full", func(s *server) {
			s.statFilesystem = func(string) (nodeFilesystem, error) {
				return nodeFilesystem{total: 1 << 40, free: 0, inodes: 100, freeInodes: 100}, nil
			}
		}, "disk budget"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := limitsServer()
			tc.setup(s)
			p := &project{vms: map[string]*vm{}}
			err := s.reserveResources(p, []ecosystem.WireUnitSpec{unit})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v", err)
			}
			if len(s.reservations) != 0 {
				t.Fatal("rejection reserved capacity")
			}
		})
	}
}

func TestAdmissionBoundariesAndConfiguration(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	t.Setenv("NAOKI_NODE_MEMORY_BUDGET_PCT", "50")
	t.Setenv("NAOKI_NODE_DISK_BUDGET_PCT", "50")
	unit := ecosystem.WireUnitSpec{Name: "vm", Memory: 1 << 30}
	cost := requestedResources(unit)
	s := limitsServer()
	s.hostRAM = func() (uint64, error) { return cost.memory * 2, nil }
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: cost.disk * 2, free: cost.disk * 2, inodes: 100, freeInodes: 5}, nil
	}
	p := &project{vms: map[string]*vm{}}
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{unit}); err != nil {
		t.Fatal(err)
	}
	s.projects["test"] = p
	p.vms["vm"] = &vm{}
	s.releaseResources(p)
	if p.vms["vm"].resources != cost {
		t.Fatal("reservation lost on boot")
	}
	if err := s.reserveResources(&project{}, []ecosystem.WireUnitSpec{unit}); err == nil {
		t.Fatal("live VM not counted")
	}
	for _, invalid := range []string{"-1", "0", "bad", "101"} {
		t.Setenv("NAOKI_NODE_MEMORY_BUDGET_PCT", invalid)
		if limitPercent("NAOKI_NODE_MEMORY_BUDGET_PCT", 85) != 85 {
			t.Fatal("invalid percentage")
		}
	}
	if addResource(math.MaxUint64, 1) != math.MaxUint64 {
		t.Fatal("resource overflow")
	}
}

func sparseDisk(t *testing.T, path string, apparent int64) uint64 {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(strings.Repeat("x", 4096))); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(apparent); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	allocated, err := allocatedFileBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	if allocated == 0 || allocated >= uint64(apparent) {
		t.Fatalf("not sparse: allocated=%d apparent=%d", allocated, apparent)
	}
	return allocated
}

func TestAdmissionAdoptedVMsAndSparseGrowth(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "rootfs.ext4")
	ephemeral := filepath.Join(dir, "ephemeral-0.ext4")
	allocated := sparseDisk(t, root, 8<<30) + sparseDisk(t, ephemeral, 8<<30)
	for _, jailed := range []bool{false, true} {
		t.Run(fmt.Sprint(jailed), func(t *testing.T) {
			cfg := fmt.Sprintf(`{"machine-config":{"mem_size_mib":4096},"drives":[{"path_on_host":%q},{"path_on_host":%q}]}`, root, ephemeral)
			writeTestFile(t, filepath.Join(dir, "config.json"), cfg, 0600)
			adopted := &vm{vmDir: dir}
			if jailed {
				adopted.jail = &vmJail{}
			}
			cost := vmResources(adopted)
			if cost.memory != 4<<30+vmOverheadBytes || cost.disk != allocated || cost.vms != 1 {
				t.Fatalf("adopted=%+v", cost)
			}
			s := limitsServer()
			s.projects["adopted"] = &project{vms: map[string]*vm{"adopted": adopted}}
			s.hostRAM = func() (uint64, error) { return 5 << 30, nil }
			if s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new", Memory: 1 << 30}}) == nil {
				t.Fatal("adopted memory ignored")
			}
		})
	}
	unit := ecosystem.WireUnitSpec{Name: "new", RootfsTemplate: root, RootfsSizeMB: 32768}
	before := requestedResources(unit)
	unit.RootfsSizeMB = 1048576
	t.Setenv("NAOKI_EPHEMERAL_MOUNT_SIZE_MB", "1048576")
	if after := requestedResources(unit); after != before {
		t.Fatalf("apparent growth changed estimate: before=%+v after=%+v", before, after)
	}
	s := limitsServer()
	p := &project{vms: map[string]*vm{}}
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{unit}); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(root, 1<<40); err != nil {
		t.Fatal(err)
	}
	if err := s.reserveActualRootfs(p, "new", root); err != nil {
		t.Fatal(err)
	}
	if s.reservations[p]["new"] != before {
		t.Fatal("sparse growth charged apparent size")
	}
}

func TestAdmissionRemeasuresUncachedTemplateAllocation(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	p := &project{vms: map[string]*vm{}}
	unit := ecosystem.WireUnitSpec{Name: "new", Image: "uncached"}
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{unit}); err != nil {
		t.Fatal(err)
	}
	template := filepath.Join(t.TempDir(), "template.ext4")
	allocated := sparseDisk(t, template, 32<<30)
	// Initial admission held just the 256 MiB ephemeral estimate. No room is
	// available for this newly materialized template, despite its sparse size.
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: ephemeralEstimateBytes * 2, free: ephemeralEstimateBytes * 2, inodes: 100, freeInodes: 100}, nil
	}
	t.Setenv("NAOKI_NODE_DISK_BUDGET_PCT", "50")
	if s.reserveActualRootfs(p, "new", template) == nil {
		t.Fatal("late template allocation bypassed disk budget")
	}
	s.statFilesystem = fakeNodeFilesystem
	if err := s.reserveActualRootfs(p, "new", template); err != nil {
		t.Fatal(err)
	}
	if got := s.reservations[p]["new"].disk; got != ephemeralEstimateBytes+allocated {
		t.Fatalf("disk=%d", got)
	}
}

func TestAdmissionConcurrentReservations(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	s := limitsServer()
	start := make(chan struct{})
	results := make(chan error, 32)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}})
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	admitted := 0
	for err := range results {
		if err == nil {
			admitted++
		}
	}
	if admitted != 1 {
		t.Fatalf("admitted=%d", admitted)
	}
}

func TestAdmissionHandlersRejectBeforeBoot(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	s.hostRAM = func() (uint64, error) { return 1, nil }
	booted := false
	s.bootEnvironment = func(context.Context, *project, ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
		booted = true
		return ecosystem.WireUnit{}, nil
	}
	for _, request := range []struct{ path, body string }{
		{"/v1/projects/test/environments", `{"environments":[{"name":"vm","image":"base"}]}`},
		{"/v1/image-builds/" + strings.Repeat("a", 64) + "/build", `{"base":"base"}`},
	} {
		rec := httptest.NewRecorder()
		s.routes().ServeHTTP(rec, httptest.NewRequest("POST", request.path, strings.NewReader(request.body)))
		var body ecosystem.WireError
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusServiceUnavailable || body.Code != ecosystem.CodeExhausted || booted {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
		}
		if len(s.projects) != 0 || len(s.reservations) != 0 || len(s.building) != 0 {
			t.Fatal("failed admission leaked state")
		}
	}
}

func TestAdmissionConcurrentRequestsHoldReservationDuringBoot(t *testing.T) {
	isolateLimits(t)
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	s := limitsServer()
	for _, id := range []string{"one", "two"} {
		s.projects[id] = &project{jobID: id, vms: map[string]*vm{}}
	}
	booting := make(chan struct{})
	resume := make(chan struct{})
	s.bootEnvironment = func(_ context.Context, p *project, env ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
		close(booting)
		<-resume
		p.mu.Lock()
		p.vms[env.Name] = &vm{name: env.Name}
		p.mu.Unlock()
		return ecosystem.WireUnit{Name: env.Name}, nil
	}
	s.refreshNetwork = func(context.Context, *project) error { return nil }
	s.configureHostFiles = func(context.Context, *project) {}
	request := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.routes().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/projects/"+id+"/environments", strings.NewReader(`{"environments":[{"name":"vm","image":"base"}]}`)))
		return rec
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- request("one") }()
	select {
	case <-booting:
	case <-time.After(5 * time.Second):
		t.Fatal("boot not started")
	}
	rec := request("two")
	close(resume)
	first := <-done
	if first.Code != http.StatusAccepted || rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("statuses=%d,%d", first.Code, rec.Code)
	}
	for _, p := range s.projects {
		if p.ttlTimer != nil {
			p.ttlTimer.Stop()
		}
	}
}

func TestAdmissionPendingBuildsAndOutputStaging(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	p := &project{vms: map[string]*vm{}}
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "build", RootfsSizeMB: 32768}}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "template.ext4")
	allocated := sparseDisk(t, root, 32<<30)
	if got := directoryAllocatedBytes(dir); got != allocated {
		t.Fatalf("pending allocated=%d want=%d", got, allocated)
	}
	// Per-build expanded-byte caps must not become physical budget estimates.
	t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "1099511627776")
	if err := s.reserveBuildOutput(p, root); err != nil {
		t.Fatal(err)
	}
	if got := s.reservations[p][""].disk; got != 2*allocated {
		t.Fatalf("staging estimate=%d want=%d", got, 2*allocated)
	}
	s.releaseResources(p)
	// Pending bytes are already in statfs usage. Adding them a second time
	// would reject this provision even though physical use has headroom.
	s.imageBuilds["pending"] = &pendingImageBuild{diskBytes: 512 << 20}
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 1 << 30, free: 512 << 20, inodes: 100, freeInodes: 100}, nil
	}
	if err := s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "new"}}); err != nil {
		t.Fatal(err)
	}
	s.releaseResources(p)
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 1 << 30, free: 224 << 20, inodes: 100, freeInodes: 100}, nil
	}
	if s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "new"}}) == nil {
		t.Fatal("pending physical use bypassed budget")
	}
}

func TestAdmissionRetainsTeardownCommitments(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	p := &project{vms: map[string]*vm{"old": {resources: requestedResources(ecosystem.WireUnitSpec{})}}}
	s.projects["old"] = p
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	s.mu.Lock()
	if !s.reserveTeardownLocked(p) {
		t.Fatal("teardown did not hold capacity")
	}
	delete(s.projects, "old")
	s.mu.Unlock()
	if s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}}) == nil {
		t.Fatal("capacity released before teardown")
	}
	s.releaseResources(p)
	if err := s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}}); err != nil {
		t.Fatal(err)
	}
}

func TestJailerDisabledStartupWarning(t *testing.T) {
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(old) })
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "")
	logVMMIsolation()
	if strings.Count(output.String(), "limits require the jailer") != 1 {
		t.Fatalf("warning=%s", output.String())
	}
	output.Reset()
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "1")
	logVMMIsolation()
	if output.Len() != 0 {
		t.Fatal("enabled jailer warned")
	}
}

func TestAdmissionConcurrentPhysicalDiskReservations(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 1 << 30, free: 512 << 20, inodes: 100, freeInodes: 100}, nil
	}
	start := make(chan struct{})
	results := make(chan error, 16)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}})
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	admitted := 0
	for err := range results {
		if err == nil {
			admitted++
		}
	}
	if admitted != 1 {
		t.Fatalf("physical reservations admitted %d requests", admitted)
	}
}

func TestAdmissionUnmeasurableVMFallback(t *testing.T) {
	isolateLimits(t)
	for _, tc := range []struct {
		name, config string
		known, want  uint64
	}{
		{"missing config", "", 0, 1<<30 + vmOverheadBytes},
		{"malformed config", "{", 0, 1<<30 + vmOverheadBytes},
		{"invalid memory", `{"machine-config":{"mem_size_mib":0}}`, 0, 1<<30 + vmOverheadBytes},
		{"missing disk", `{"machine-config":{"mem_size_mib":4096},"drives":[{"path_on_host":"missing.ext4"}]}`, 0, 4<<30 + vmOverheadBytes},
		{"known memory", "", 8<<30 + vmOverheadBytes, 8<<30 + vmOverheadBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			old := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(old)
			dir := t.TempDir()
			if tc.config != "" {
				writeTestFile(t, filepath.Join(dir, "config.json"), tc.config, 0600)
			}
			v := &vm{vmDir: dir, resources: resourceCommitment{memory: tc.known}}
			s := limitsServer()
			s.projects["existing"] = &project{vms: map[string]*vm{"adopted": v}}
			for range 2 {
				p := &project{vms: map[string]*vm{}}
				if err := s.reserveResources(p, []ecosystem.WireUnitSpec{{Name: "new"}}); err != nil {
					t.Fatalf("unreadable VM blocked admission: %v", err)
				}
				s.releaseResources(p)
			}
			cost := vmResources(v)
			if cost.vms != 1 || cost.memory != tc.want || cost.disk != 0 {
				t.Fatalf("fallback=%+v", cost)
			}
			if got := strings.Count(output.String(), "VM resource measurement unavailable"); got != 1 {
				t.Fatalf("warnings=%d: %s", got, output.String())
			}
			// The fallback still participates in memory and VM capacity checks.
			s.hostRAM = func() (uint64, error) { return tc.want, nil }
			if s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}}) == nil {
				t.Fatal("fallback memory not counted")
			}
			t.Setenv("NAOKI_NODE_MAX_VMS", "1")
			s.hostRAM = fakeHostRAM
			if s.reserveResources(&project{}, []ecosystem.WireUnitSpec{{Name: "new"}}) == nil {
				t.Fatal("unreadable VM not counted")
			}
		})
	}
}

func TestAdmissionCachesKnownAdoptedMemory(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	disk := filepath.Join(dir, "rootfs.ext4")
	sparseDisk(t, disk, 32<<30)
	config := filepath.Join(dir, "config.json")
	writeTestFile(t, config, fmt.Sprintf(`{"machine-config":{"mem_size_mib":8192},"drives":[{"path_on_host":%q}]}`, disk), 0600)
	v := &vm{vmDir: dir}
	if cost := vmResources(v); cost.memory != 8<<30+vmOverheadBytes {
		t.Fatalf("overhead not fixed: %+v", cost)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if cost := vmResources(v); cost.memory != 8<<30+vmOverheadBytes || cost.disk != 0 {
		t.Fatalf("known memory lost: %+v", cost)
	}
	for _, memory := range []int{512 << 20, 1 << 30, 8 << 30} {
		if cost := requestedResources(ecosystem.WireUnitSpec{Memory: memory}); cost.memory != uint64(memory)+vmOverheadBytes {
			t.Fatalf("requested overhead=%+v", cost)
		}
	}
}

func TestAdmissionProductionSnapshotAndStartupHeadroom(t *testing.T) {
	isolateLimits(t)
	s := limitsServer()
	ram := uint64(624) * (1 << 30) / 10
	s.hostRAM = func() (uint64, error) { return ram, nil }
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 466 << 30, free: 402 << 30, inodes: 10000, freeInodes: 9000}, nil
	}
	p := &project{vms: map[string]*vm{}}
	s.projects["existing"] = p
	for i := range 23 {
		dir := filepath.Join(dataDir, fmt.Sprint(i))
		var drives []map[string]string
		for j := range 4 {
			disk := filepath.Join(dir, fmt.Sprintf("disk-%d.ext4", j))
			sparseDisk(t, disk, 3<<30) // 92 files, 276 GiB apparent; tiny allocation
			drives = append(drives, map[string]string{"path_on_host": disk})
		}
		memory := 1024
		if i == 22 {
			memory = 10240
		} // 32 GiB guest memory in total
		config, err := json.Marshal(map[string]any{"machine-config": map[string]int{"mem_size_mib": memory}, "drives": drives})
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(dir, "config.json"), string(config), 0600)
		p.vms[fmt.Sprint(i)] = &vm{vmDir: dir}
	}
	var output bytes.Buffer
	old, flags := log.Writer(), log.Flags()
	log.SetOutput(&output)
	log.SetFlags(0)
	defer func() { log.SetOutput(old); log.SetFlags(flags) }()
	s.logResourceHeadroom()
	want := fmt.Sprintf("node headroom: vms=23/64 memory_bytes=%d/%d disk_used_bytes=%d/%d\n", uint64(32<<30+23*vmOverheadBytes), percent(ram, 85), uint64(64<<30), percent(466<<30, 80))
	if output.String() != want {
		t.Fatalf("headroom log=%q want=%q", output.String(), want)
	}
	template := filepath.Join(t.TempDir(), "template.ext4")
	allocated := sparseDisk(t, template, 32<<30)
	unit := ecosystem.WireUnitSpec{Name: "new", RootfsTemplate: template, RootfsSizeMB: 1048576, Memory: 1 << 30, Mounts: []ecosystem.WireMount{{Path: "/cache", Ephemeral: true}}}
	cost := requestedResources(unit)
	if cost.disk != allocated+2*ephemeralEstimateBytes {
		t.Fatalf("new VM estimate=%+v", cost)
	}
	if err := s.reserveResources(&project{}, []ecosystem.WireUnitSpec{unit}); err != nil {
		t.Fatalf("legitimate provision rejected: %v", err)
	}
}
