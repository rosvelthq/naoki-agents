package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"naokiagents/services/ecosystem"
)

const (
	vmOverheadBytes        = 128 << 20
	ephemeralEstimateBytes = 256 << 20
)

type resourceCommitment struct{ vms, memory, disk, rootfs uint64 }
type nodeFilesystem struct{ total, free, inodes, freeInodes uint64 }
type admissionError struct{ reason string }

func (e *admissionError) Error() string { return "node capacity exhausted: " + e.reason }
func exhausted(reason string) error {
	log.Printf("resource admission rejected: %s", reason)
	return &admissionError{reason}
}

func limitValue(key string, fallback uint64) uint64 {
	n, err := strconv.ParseUint(strings.TrimSpace(os.Getenv(key)), 10, 64)
	if err != nil || n == 0 {
		return fallback
	}
	return n
}

func limitPercent(key string, fallback uint64) uint64 {
	n := limitValue(key, fallback)
	if n > 100 {
		return fallback
	}
	return n
}

func percent(n, pct uint64) uint64 { return n/100*pct + n%100*pct/100 }
func addResource(a, b uint64) uint64 {
	if b > math.MaxUint64-a {
		return math.MaxUint64
	}
	return a + b
}

func (a resourceCommitment) add(b resourceCommitment) resourceCommitment {
	return resourceCommitment{addResource(a.vms, b.vms), addResource(a.memory, b.memory), addResource(a.disk, b.disk), 0}
}

func requestedResources(env ecosystem.WireUnitSpec) resourceCommitment {
	mem := uint64(512 << 20)
	if env.Memory >= 1<<20 {
		mem = uint64(env.Memory)
	}

	template := env.RootfsTemplate
	if template == "" {
		template = templateRootfsPath(env.Image)
	}
	// A cache miss is remeasured after extraction, before any writable clone.
	rootfs, _ := allocatedFileBytes(template)
	disk := rootfs
	for range resolveEphemeralMounts(env.Mounts) {
		disk = addResource(disk, ephemeralEstimateBytes)
	}
	return resourceCommitment{1, addResource(mem, vmOverheadBytes), disk, rootfs}
}

// Resolve before taking the admission lock; template keys are manifest digests,
// never mutable image references. Cold imports reserve both work disk and photo.
func admissionResources(ctx context.Context, env ecosystem.WireUnitSpec) (resourceCommitment, error) {
	if selectedDiskBackend() != guestDisksBackend || env.RootfsTemplate != "" || env.Image == "" {
		return requestedResources(env), nil
	}
	source, err := resolveGuestImageOnce(ctx, env.Image)
	if err != nil {
		return resourceCommitment{}, err
	}
	env.RootfsTemplate = guestTemplateRootfsPath(source.digest)
	cost := requestedResources(env)
	if _, err := os.Stat(env.RootfsTemplate); os.IsNotExist(err) {
		sizeMB, err := guestImportRootMB(env.RootfsSizeMB)
		if err != nil {
			return cost, err
		}
		logical := uint64(sizeMB) << 20
		cost.rootfs = addResource(logical, logical)
		cost.disk = addResource(cost.disk, cost.rootfs)
	} else if err != nil {
		return cost, err
	}
	return cost, nil
}

// Caller holds p.mu when v is published. Cache only known memory: allocated
// disk blocks change as sparse guests write, so each measurement reads them.
func vmResources(v *vm) resourceCommitment {
	cost := resourceCommitment{vms: 1, memory: v.resources.memory}
	if cost.memory == 0 {
		cost.memory = 1<<30 + vmOverheadBytes
	}
	fallback := func() resourceCommitment {
		v.resourceWarning.Do(func() {
			log.Printf("VM resource measurement unavailable: pid=%d; using known/default memory and zero disk", v.fcPID)
		})
		cost.disk = 0
		return cost
	}
	if v.vmDir == "" {
		return fallback()
	}
	raw, err := os.ReadFile(filepath.Join(v.vmDir, "config.json"))
	if err != nil {
		return fallback()
	}
	var cfg struct {
		Machine struct {
			Memory uint64 `json:"mem_size_mib"`
		} `json:"machine-config"`
		Drives []struct {
			Path     string `json:"path_on_host"`
			ReadOnly bool   `json:"is_read_only"`
		} `json:"drives"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return fallback()
	}
	if cfg.Machine.Memory == 0 || cfg.Machine.Memory > math.MaxUint64>>20 {
		return fallback()
	}
	cost.memory = max(v.resources.memory, addResource(cfg.Machine.Memory<<20, vmOverheadBytes))
	v.resources.memory = cost.memory
	disks := 0
	for _, d := range cfg.Drives {
		if d.ReadOnly {
			continue
		}
		path := d.Path
		if v.jail != nil {
			path = filepath.Join(v.vmDir, filepath.Base(path))
		}
		allocated, err := allocatedFileBytes(path)
		if err != nil {
			return fallback()
		}
		cost.disk = addResource(cost.disk, allocated)
		disks++
	}
	if disks == 0 {
		return fallback()
	}
	return cost
}

// Caller holds the server lock. A reservation replaces the same VM in the live
// count until boot completes; this avoids both a gap and double counting.
func (s *server) committedResourcesLocked() resourceCommitment {
	var total resourceCommitment
	for _, reservations := range s.reservations {
		for _, r := range reservations {
			total = total.add(r)
		}
	}
	for _, p := range s.projects {
		p.mu.Lock()
		for name, v := range p.vms {
			if _, reserved := s.reservations[p][name]; reserved {
				continue
			}
			total = total.add(vmResources(v))
		}
		p.mu.Unlock()
	}

	for _, p := range s.imageBuilds {
		total.disk = addResource(total.disk, p.diskBytes)
	}
	return total
}

func (s *server) checkResourcesLocked(extra resourceCommitment) error {
	return s.checkResourcesWithPeersLocked(extra, resourceCommitment{})
}

func (s *server) checkResourcesWithPeersLocked(extra, peers resourceCommitment) error {
	total := s.committedResourcesLocked().add(peers)
	if total.add(extra).vms > limitValue("NAOKI_NODE_MAX_VMS", 64) {
		return exhausted("VM limit")
	}
	ramFn := s.hostRAM
	if ramFn == nil {
		ramFn = hostRAMBytes
	}
	ram, err := ramFn()
	if err != nil || ram == 0 {
		return exhausted("cannot measure host memory")
	}
	if total.add(extra).memory > percent(ram, limitPercent("NAOKI_NODE_MEMORY_BUDGET_PCT", 85)) {
		return exhausted("memory budget")
	}
	return s.checkDiskWithPeersLocked(extra, peers)
}

func (s *server) checkDiskHeadroomLocked(extra resourceCommitment) error {
	return s.admitLocked(extra, true)
}

func (s *server) checkDiskWithPeersLocked(extra, peers resourceCommitment) error {
	fsFn := s.statFilesystem
	if fsFn == nil {
		fsFn = dataFilesystem
	}
	fs, err := fsFn(dataDir)
	if err != nil || fs.total == 0 || fs.inodes == 0 {
		return exhausted("cannot measure data filesystem")
	}
	if fs.freeInodes < fs.inodes/20+min(fs.inodes%20, 1) {
		return exhausted("free inodes below 5 percent")
	}
	// statfs already includes live VM disks, pending builds, caches and partial
	// outputs. Add only held estimates and this request, never apparent sizes.
	disk := addResource(filesystemUsed(fs), addResource(s.reservedDiskLocked(), peers.disk))
	if addResource(disk, extra.disk) > percent(fs.total, limitPercent("NAOKI_NODE_DISK_BUDGET_PCT", 80)) {
		return exhausted("disk budget")
	}

	return nil
}

func (s *server) reserveResources(p *project, units []ecosystem.WireUnitSpec, contexts ...context.Context) error {
	ctx := context.Background()
	if len(contexts) > 0 {
		ctx = contexts[0]
	}
	return s.reserveResourcesWithOverlay(p, units, ctx, false)
}

func (s *server) reserveResourcesWithOverlay(p *project, units []ecosystem.WireUnitSpec, ctx context.Context, overlay bool) error {
	var extra resourceCommitment
	costs := make(map[string]resourceCommitment, len(units))
	for _, env := range units {
		cost, err := admissionResources(ctx, env)
		if err != nil {
			return err
		}
		if overlay {
			// The photo is already counted by statfs; only the new sparse upper
			// needs the same write estimate as other new work disks.
			cost.disk = addResource(cost.disk-cost.rootfs, ephemeralEstimateBytes)
			cost.rootfs = ephemeralEstimateBytes
		}
		extra = extra.add(cost)
		costs[strings.TrimSpace(env.Name)] = cost
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.admitLocked(extra, false); err != nil {
		return err
	}
	if s.reservations == nil {
		s.reservations = make(map[*project]map[string]resourceCommitment)
	}
	if s.reservations[p] == nil {
		s.reservations[p] = make(map[string]resourceCommitment)
	}
	for name, cost := range costs {
		s.reservations[p][name] = cost
	}
	return nil
}

func (s *server) releaseResources(p *project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.mu.Lock()
	for name, cost := range s.reservations[p] {
		if v := p.vms[name]; v != nil {
			v.resources = cost
		}
	}
	p.mu.Unlock()
	delete(s.reservations, p)
	s.releaseAdmissionLocked()
}

// Template allocation can become known only after OCI extraction. Recheck
// before cloning; sparse rootfs growth does not reserve apparent capacity.
func (s *server) reserveActualRootfs(p *project, name, template string) error {
	size, err := allocatedFileBytes(template)
	if err != nil {
		return err
	}
	return s.reserveRootfsBytes(p, name, size)
}

func (s *server) reserveRootfsBytes(p *project, name string, size uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.reservations[p][name]
	if !ok {
		return errors.New("VM boot requires a resource reservation")
	}
	// The initial disk includes ephemeral drives. Keep any conservative excess.
	extra := uint64(0)
	if size > old.rootfs {
		extra = size - old.rootfs
	}
	if extra > 0 {
		if err := s.admitLocked(resourceCommitment{disk: extra}, false); err != nil {
			return err
		}
		old.disk = addResource(old.disk, extra)
		old.rootfs = size
		s.reservations[p][name] = old
	}
	return nil
}

// Keep staging copies and exported OCI data committed until ownership moves to
// the pending-build record, including while the build VM is being destroyed.
func (s *server) reserveBuildOutput(p *project, rootfs string) error {
	allocated, err := allocatedFileBytes(rootfs)
	if err != nil {
		return err
	}
	extra := resourceCommitment{disk: addResource(allocated, allocated)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.admitLocked(extra, false); err != nil {
		return err
	}
	s.reservations[p][""] = extra
	return nil
}

func logVMMIsolation() {
	if !jailerEnabled() {
		log.Printf("VMM CPU and memory cgroup limits require the jailer; jailer is disabled")
	}
}

// Caller holds s.mu and p.opMu. Explicit DELETE/TTL removes a project from the
// routing map before stopping it; retain its commitment throughout that work.
func (s *server) reserveTeardownLocked(p *project) bool {
	if s.reservations[p] != nil {
		return false
	}
	if s.reservations == nil {
		s.reservations = make(map[*project]map[string]resourceCommitment)
	}
	reservations := make(map[string]resourceCommitment)
	p.mu.Lock()
	for name, v := range p.vms {
		cost := vmResources(v)
		cost.disk = 0 // physical allocation remains in statfs until deletion
		reservations[name] = cost
	}
	p.mu.Unlock()
	s.reservations[p] = reservations
	return true
}

func filesystemUsed(fs nodeFilesystem) uint64 { return fs.total - min(fs.free, fs.total) }

func (s *server) reservedDiskLocked() uint64 {
	disk := s.exportOutstanding
	for _, reservations := range s.reservations {
		for _, r := range reservations {
			disk = addResource(disk, r.disk)
		}
	}
	return disk
}

func (s *server) logResourceHeadroom() {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := s.committedResourcesLocked()
	ramFn := s.hostRAM
	if ramFn == nil {
		ramFn = hostRAMBytes
	}
	ram, err := ramFn()
	if err != nil || ram == 0 {
		log.Printf("node headroom unavailable: cannot measure host memory")
		return
	}
	fsFn := s.statFilesystem
	if fsFn == nil {
		fsFn = dataFilesystem
	}
	fs, err := fsFn(dataDir)
	if err != nil || fs.total == 0 || fs.inodes == 0 {
		log.Printf("node headroom unavailable: cannot measure data filesystem")
		return
	}
	log.Printf("node headroom: vms=%d/%d memory_bytes=%d/%d disk_used_bytes=%d/%d", total.vms, limitValue("NAOKI_NODE_MAX_VMS", 64), total.memory, percent(ram, limitPercent("NAOKI_NODE_MEMORY_BUDGET_PCT", 85)), filesystemUsed(fs), percent(fs.total, limitPercent("NAOKI_NODE_DISK_BUDGET_PCT", 80)))
}
