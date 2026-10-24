package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func shouldSkipOrphanGC(discoverErr error) bool {
	// JSON is not SoT — only skip GC when we could not observe Firecracker.
	return discoverErr != nil
}

// reconcileRuntime treats live Firecracker as the runtime source of truth.
// state.json is a publish-gate overlay (TTL, ports, image, stable projectId).
func (s *server) reconcileRuntime() error {
	// Fail before discovery or cleanup if this host cannot pin process identity.
	if err := checkProcessHandles(); err != nil {
		return err
	}
	path := runtimeStatePath()
	vmRoot := filepath.Join(dataDir, "vms")

	live, discoverErr := discoverLiveVMs(vmRoot)
	discovered := live
	defer func() {
		for _, v := range discovered {
			if v.process != nil && !v.process.retained {
				v.process.process.release()
			}
		}
	}()
	if discoverErr != nil {
		log.Printf("reconcile: discovery failed: %v — skip orphan GC (fail-closed)", discoverErr)
		// Preserve the legacy flag-off path when there are no jail reservations.
		// An enabled or previously used jailer must never clean up an ambiguous
		// runtime, even after the feature flag has been disabled.
		jails, jailErr := allJails()
		if jailerEnabled() || jailErr != nil || len(jails) > 0 {
			return discoverErr
		}
	} else {
		log.Printf("reconcile: discovered %d live firecracker vm(s)", len(live))
		var err error
		live, err = cleanupOverlayVerifies(live)
		if err != nil {
			return err
		}
	}

	st, loadErr := loadRuntimeState(path)
	if loadErr != nil {
		log.Printf("reconcile: state gate %s unreadable: %v — overlay empty", path, loadErr)
		st = emptyDurableState()
	}

	liveByKey := make(map[string]liveVM, len(live))
	for _, v := range live {
		liveByKey[liveVMKey(v.JobID, v.Name)] = v
	}

	// Drop gate entries that have no live Firecracker — JSON cannot resurrect.
	for id, dp := range st.Projects {
		if projectHasLiveVM(dp, liveByKey) {
			continue
		}
		log.Printf("reconcile: gate project %s has no live firecracker — cleanup", id)
		cleanupDurableProjectResources(dp)
	}

	merged := buildFromLiveWithOverlay(live, st)

	keepBridges := map[string]struct{}{}
	keepSubnets := map[string]struct{}{}
	keepTaps := map[string]struct{}{}
	keepVMDirs := map[string]struct{}{}
	keepPorts := map[int]struct{}{}

	readopted := 0
	dropped := 0
	for id, dp := range merged.Projects {
		p, ok := s.adoptDurableProject(id, dp)
		if !ok {
			dropped++
			if !projectHasLiveVM(dp, liveByKey) {
				cleanupDurableProjectResources(dp)
			}
			continue
		}
		p.opMu.Lock()
		if !s.registerReadoptedProject(id, p) {
			p.opMu.Unlock()
			dropped++
			continue
		}
		readopted++
		trackProjectKeeps(p, keepBridges, keepTaps, keepVMDirs, keepPorts)
		keepSubnets[fmt.Sprintf("%s%d.0/24", subnetPrefix(), p.subnetOctet)] = struct{}{}
		_ = s.refreshProjectNetwork(context.Background(), p)
		s.configureProjectHosts(context.Background(), p)
		p.refreshRunningStatus()
		p.opMu.Unlock()
	}

	// Anything still live but not adopted must stay out of GC.
	for _, v := range live {
		if octet := subnetOctetFromGateway(v.Gateway); octet > 0 {
			keepSubnets[fmt.Sprintf("%s%d.0/24", subnetPrefix(), octet)] = struct{}{}
		}
		if v.Bridge != "" {
			keepBridges[v.Bridge] = struct{}{}
		}
		if v.Tap != "" {
			keepTaps[v.Tap] = struct{}{}
		}
		if v.VmDir != "" {
			keepVMDirs[filepath.Clean(v.VmDir)] = struct{}{}
		}
	}

	if shouldSkipOrphanGC(discoverErr) {
		log.Printf("reconcile: skipping orphan GC after discovery failure")
	} else {
		gcOrphanNetwork(keepBridges, keepTaps)
		cleanupStaleBridgeEgress(context.Background(), keepBridges, keepSubnets)
		gcOrphanDNS(keepBridges)
		gcOrphanJails(keepVMDirs)
		gcOrphanVMDirs(keepVMDirs)
		reclaimPublishPortRangeExcept(keepPorts)
	}

	s.persistState()
	log.Printf("reconcile: readopted=%d dropped=%d live=%d state=%s discoverErr=%v loadErr=%v",
		readopted, dropped, len(live), path, discoverErr != nil, loadErr != nil)
	return nil
}

func projectHasLiveVM(dp durableProject, liveByKey map[string]liveVM) bool {
	job := dp.JobID
	for name, dvm := range dp.VMs {
		if _, ok := liveByKey[liveVMKey(job, name)]; ok {
			return true
		}
		if _, ok := liveByKey[liveVMKey(sanitizeID(job), name)]; ok {
			return true
		}
		if dvm.VmDir != "" {
			for _, v := range liveByKey {
				if filepath.Clean(v.VmDir) == filepath.Clean(dvm.VmDir) {
					return true
				}
			}
		}
	}
	return false
}

func trackProjectKeeps(p *project, bridges, taps, dirs map[string]struct{}, ports map[int]struct{}) {
	if p.bridge != "" {
		bridges[p.bridge] = struct{}{}
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, v := range p.vms {
		if v.tap != "" {
			taps[v.tap] = struct{}{}
		}
		if v.vmDir != "" {
			dirs[filepath.Clean(v.vmDir)] = struct{}{}
		}
		for _, port := range v.publishedPorts {
			if port > 0 {
				ports[port] = struct{}{}
			}
		}
	}
}

// buildFromLiveWithOverlay builds the adopt set from live Firecracker only.
// state.json overlays metadata (stable projectId, TTL, image, publish ports)
// when it matches a live VM — it never invents runtime that is not live.
func buildFromLiveWithOverlay(live []liveVM, st durableState) durableState {
	out := emptyDurableState()
	byJob := map[string][]liveVM{}
	for _, v := range live {
		byJob[v.JobID] = append(byJob[v.JobID], v)
	}

	for jobDir, vms := range byJob {
		dp := durableProjectFromLive(jobDir, vms)
		projectID := jobDir
		if id, overlay, ok := findStateOverlay(st, jobDir, vms); ok {
			projectID = id
			dp.JobID = id
			if overlay.ExpiresAt != nil {
				dp.ExpiresAt = overlay.ExpiresAt
			}
			if overlay.DnsmasqPID > 0 {
				dp.DnsmasqPID = overlay.DnsmasqPID
			}
			for name, dvm := range dp.VMs {
				if ov, ok := overlay.VMs[name]; ok {
					// Never downgrade a vsock VM because one metadata source is old.
					if dvm.ControlTransport == "" {
						dvm.ControlTransport = ov.ControlTransport
					}
					if dvm.DiskBackend == "" {
						dvm.DiskBackend = ov.DiskBackend
					}
					dvm.Template = ov.Template
					dvm.Image = ov.Image
					dvm.PublishedPorts = append([]int(nil), ov.PublishedPorts...)
					dvm.ContainerPorts = append([]int(nil), ov.ContainerPorts...)
					dp.VMs[name] = dvm
				}
			}
		}
		out.Projects[projectID] = dp
	}
	return out
}

func findStateOverlay(st durableState, jobDir string, live []liveVM) (projectID string, overlay durableProject, ok bool) {
	liveDirs := map[string]struct{}{}
	for _, v := range live {
		liveDirs[filepath.Clean(v.VmDir)] = struct{}{}
	}
	for id, dp := range st.Projects {
		if sanitizeID(id) == jobDir || id == jobDir {
			return id, dp, true
		}
		for _, dvm := range dp.VMs {
			if dvm.VmDir == "" {
				continue
			}
			if _, hit := liveDirs[filepath.Clean(dvm.VmDir)]; hit {
				return id, dp, true
			}
		}
	}
	return "", durableProject{}, false
}

func (s *server) adoptDurableProject(id string, dp durableProject) (*project, bool) {
	if strings.TrimSpace(id) == "" {
		return nil, false
	}
	if dp.ExpiresAt != nil && !dp.ExpiresAt.IsZero() && time.Now().After(dp.ExpiresAt.UTC()) {
		log.Printf("reconcile: project %s expired at %s", id, dp.ExpiresAt.UTC().Format(time.RFC3339))
		return nil, false
	}
	if !isNodeBridge(dp.Bridge) || dp.SubnetOctet <= 0 || !linkExists(dp.Bridge) {
		return nil, false
	}

	p := &project{
		jobID:       id,
		vms:         make(map[string]*vm),
		bridge:      dp.Bridge,
		gateway:     dp.Gateway,
		subnetOctet: dp.SubnetOctet,
		nextPodHost: dp.NextPodHost,
		dnsmasqPID:  dp.DnsmasqPID,
	}
	if p.nextPodHost < 2 {
		p.nextPodHost = 2
	}
	if dp.ExpiresAt != nil {
		p.expiresAt = dp.ExpiresAt.UTC()
	}

	// Honour expiry before republishing ports / adopting VMs.
	if !p.expiresAt.IsZero() && time.Until(p.expiresAt) <= 0 {
		return nil, false
	}

	lease, err := acquireBridgeEgress(p.bridge, fmt.Sprintf("%s%d.0/24", subnetPrefix(), p.subnetOctet))
	if err != nil {
		log.Printf("reconcile: bridge lease: %v", err)
		return nil, false
	}
	lease.adopted = true
	p.egress = lease
	alive := 0
	for name, dvm := range dp.VMs {
		v, ok := adoptDurableVM(dvm)
		if !ok {
			cleanupDurableVMResources(dvm)
			continue
		}
		p.vms[name] = v
		alive++
	}
	if alive == 0 {
		lease.release()
		return nil, false
	}

	if dp.ExpiresAt == nil && looksDiscoveryOnly(dp) {
		// Immortal discovery orphans are unsafe for enterprise nodes.
		p.expiresAt = time.Now().Add(time.Duration(defaultProjectTTLMinutes) * time.Minute)
	}
	return p, true
}

// registerReadoptedProject owns the handoff from adoption to TTL. Registration
// precedes arming, and opMu (held by the caller) keeps expiry behind startup's
// network refresh. A deadline crossed during adoption is cleaned up immediately.
func (s *server) registerReadoptedProject(id string, p *project) bool {
	s.mu.Lock()
	s.projects[id] = p
	s.mu.Unlock()
	if !p.expiresAt.IsZero() {
		if !time.Now().Before(p.expiresAt) {
			_ = s.destroyProjectLocked(id, p)
			return false
		}
		s.armProjectDeadline(id, p, p.expiresAt)
	}
	return true
}

func looksDiscoveryOnly(dp durableProject) bool {
	for _, v := range dp.VMs {
		if v.Image != "" || len(v.PublishedPorts) > 0 {
			return false
		}
	}
	return true
}

func adoptDurableVM(dvm durableVM) (*vm, bool) {
	if strings.TrimSpace(dvm.PodIP) == "" || strings.TrimSpace(dvm.Tap) == "" || !runtimeTapOwned(dvm.Tap) {
		return nil, false
	}
	process := dvm.process
	if process == nil {
		ref, err := pinFirecracker(dvm.FcPID, dvm.VmDir)
		if err != nil {
			return nil, false
		}
		process = &watchedVMM{process: ref}
	}
	adopted := false
	defer func() {
		if !adopted && dvm.process == nil {
			process.process.release()
		}
	}()
	if !linkExists(dvm.Tap) {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	controlVM := &vm{diskBackend: dvm.DiskBackend,
		controlTransport: dvm.ControlTransport, vmDir: dvm.VmDir, podIP: dvm.PodIP}
	defer controlVM.controlSessions.closeAndWait()
	if err := waitNkpod(ctx, controlVM); err != nil {
		log.Printf("reconcile: nkpod %s unreachable: %v", dvm.PodIP, err)
		return nil, false
	}

	forwards := make([]*forwardLease, len(dvm.PublishedPorts))
	started := make([]int, 0, len(dvm.PublishedPorts))
	failAdopt := func() (*vm, bool) {
		for _, idx := range started {
			stopPortForward(dvm.PublishedPorts[idx], forwards[idx])
		}
		return nil, false
	}
	for i, hostPort := range dvm.PublishedPorts {
		if hostPort <= 0 {
			continue
		}
		podPort := 8022
		if i < len(dvm.ContainerPorts) && dvm.ContainerPorts[i] > 0 {
			podPort = dvm.ContainerPorts[i]
		}
		fwd, err := ensurePortForward(hostPort, dvm.PodIP, podPort)
		if err != nil {
			log.Printf("reconcile: ensure publish %d -> %s:%d: %v", hostPort, dvm.PodIP, podPort, err)
			return failAdopt()
		}
		forwards[i] = fwd
		if fwd != nil {
			started = append(started, i)
		}
	}

	adopted = true
	process.retained = true
	retainTemplate(dvm.Template)
	return &vm{
		template:         dvm.Template,
		jail:             dvm.Jail,
		diskBackend:      dvm.DiskBackend,
		controlTransport: dvm.ControlTransport,
		name:             dvm.Name,
		tap:              dvm.Tap,
		podIP:            dvm.PodIP,
		fcPID:            dvm.FcPID,
		process:          process,
		vmDir:            dvm.VmDir,
		rootfs:           dvm.Rootfs,
		image:            dvm.Image,
		env:              nil, // secrets are RAM-only; not restored from disk
		containerPorts:   append([]int(nil), dvm.ContainerPorts...),
		publishedPorts:   append([]int(nil), dvm.PublishedPorts...),
		forwards:         forwards,
	}, true
}

// ensurePortForward adopts a pinned socat or starts a new verified socat.
func ensurePortForward(hostPort int, podIP string, podPort int) (*forwardLease, error) {
	reserveHostPort(hostPort)
	if f := adoptPortForward(hostPort, podIP, podPort); f != nil {
		return f, nil
	}
	return startPortForward(hostPort, podIP, podPort)
}

func adoptPortForward(hostPort int, podIP string, podPort int) *forwardLease {
	pids, err := listProcPIDs()
	if err != nil {
		return nil
	}
	f := &forwardLease{port: hostPort}
	for _, pid := range pids {
		ref, err := pinProcess(pid, func(pid int, cmd string) bool {
			return forwardCmdlineMatch(cmd, hostPort, podIP, podPort) && ownsForwardListener(pid, hostPort)
		})
		if err == nil {
			f.processes = append(f.processes, ref)
		}
	}
	if len(f.processes) == 0 {
		return nil
	}
	return f
}

func forwardCmdlineMatch(cmd string, hostPort int, podIP string, podPort int) bool {
	args := strings.Split(strings.TrimRight(cmd, "\x00"), "\x00")
	if len(args) != 3 || filepath.Base(args[0]) != "socat" {
		return false
	}
	listen := strings.Split(args[1], ",")[0]
	return listen == fmt.Sprintf("TCP-LISTEN:%d", hostPort) && args[2] == fmt.Sprintf("TCP:%s:%d", podIP, podPort)
}

func cleanupDurableProjectResources(dp durableProject) {
	if dp.Bridge != "" && !isNodeBridge(dp.Bridge) {
		return
	}
	for _, dvm := range dp.VMs {
		cleanupDurableVMResources(dvm)
	}
	// By gateway, not by the recorded pid: that pid is sudo's, and after a node
	// restart it may name an unrelated process. Killing sudo alone left dnsmasq
	// running under init.
	for _, pid := range findDNSByGateway(dp.Gateway) {
		killDNS(pid)
	}
	teardownJobBridge(dp.Bridge, fmt.Sprintf("%s%d.0/24", subnetPrefix(), dp.SubnetOctet))
	if dp.JobID != "" {
		_ = os.RemoveAll(filepath.Join(dataDir, "vms", sanitizeID(dp.JobID)))
	}
}

func cleanupDurableVMResources(dvm durableVM) {
	if !runtimeTapOwned(dvm.Tap) {
		return
	}
	// Never signal a PID that is not Firecracker for this VM dir.
	if dvm.process != nil {
		_ = stopFirecracker(dvm.process)
	} else if ref, err := pinFirecracker(dvm.FcPID, dvm.VmDir); err == nil {
		_ = stopFirecracker(&watchedVMM{process: ref})
	}
	for i, port := range dvm.PublishedPorts {
		podPort := 8022
		if i < len(dvm.ContainerPorts) && dvm.ContainerPorts[i] > 0 {
			podPort = dvm.ContainerPorts[i]
		}
		stopPortForward(port, adoptPortForward(port, dvm.PodIP, podPort))
	}
	if dvm.Tap != "" {
		_ = teardownTap(dvm.Tap)
	}
	if dvm.VmDir != "" {
		_ = os.RemoveAll(dvm.VmDir)
	}
	cleanupJail(dvm.Jail)
}

func gcOrphanNetwork(keepBridges, keepTaps map[string]struct{}) {
	out, err := exec.Command("ip", "-o", "link", "show").Output()
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSuffix(strings.Split(fields[1], "@")[0], ":")
		switch {
		case isNodeBridge(name):
			if _, keep := keepBridges[name]; keep {
				continue
			}
			teardownJobBridge(name, "")
		case isNaokiTap(name):
			if _, keep := keepTaps[name]; keep {
				continue
			}
			_ = runCmd(context.Background(), "sudo", "ip", "link", "delete", name)
		}
	}
}

// gcOrphanDNS stops every project dnsmasq whose bridge reconcile did not keep.
func gcOrphanDNS(keepBridges map[string]struct{}) {
	for _, pid := range findDNSOutside(keepBridges) {
		log.Printf("reconcile: event=orphan_dnsmasq pid=%d", pid.pid)
		killDNS(pid)
	}
}

func gcOrphanVMDirs(keep map[string]struct{}) {
	vmRoot := filepath.Join(dataDir, "vms")
	entries, err := os.ReadDir(vmRoot)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		jobDir := filepath.Join(vmRoot, ent.Name())
		envs, err := os.ReadDir(jobDir)
		if err != nil {
			continue
		}
		left := 0
		for _, envEnt := range envs {
			if !envEnt.IsDir() {
				continue
			}
			envDir := filepath.Clean(filepath.Join(jobDir, envEnt.Name()))
			if _, ok := keep[envDir]; ok {
				left++
				continue
			}
			_ = os.RemoveAll(envDir)
		}
		if left == 0 {
			_ = os.RemoveAll(jobDir)
		}
	}
}

func reclaimPublishPortRangeExcept(keep map[int]struct{}) {
	reclaimForwardProcesses(keep)
	// Reservations are local bookkeeping, never authority over a host listener.
	portMu.Lock()
	for port := range usedPorts {
		if _, ok := keep[port]; !ok {
			delete(usedPorts, port)
		}
	}
	portMu.Unlock()
}

func reserveHostPort(port int) {
	if port <= 0 {
		return
	}
	portMu.Lock()
	usedPorts[port] = true
	portMu.Unlock()
}

// checkLinkExists is the host link probe; overridden in tests.
var checkLinkExists = func(name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	return exec.Command("ip", "link", "show", "dev", name).Run() == nil
}

func linkExists(name string) bool {
	return checkLinkExists(name)
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer func() { _ = proc.Release() }()
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

func (s *server) armProjectTTL(projectID string, p *project, d time.Duration) {
	if d <= 0 {
		return
	}
	s.armProjectDeadline(projectID, p, time.Now().Add(d))
}

func (s *server) armProjectDeadline(projectID string, p *project, deadline time.Time) {
	p.mu.Lock()
	p.ttlGeneration++
	generation := p.ttlGeneration
	p.expiresAt = deadline
	if p.ttlTimer != nil {
		p.ttlTimer.Stop()
	}
	afterFunc := s.projectTimer
	if afterFunc == nil {
		afterFunc = time.AfterFunc
	}
	p.ttlTimer = afterFunc(time.Until(deadline), func() {
		if err := s.expireProject(projectID, p, generation); err != nil && err.Error() != "not found" {
			log.Printf("expire project %s: %v", projectID, err)
		}
	})
	p.mu.Unlock()
}

// serveStorageLease owns the canonical VM directory and state overlay for the
// daemon lifetime (OWN-08), including discovery, readoption and orphan GC.
type serveStorageLease struct{ files []*os.File }

func (l *serveStorageLease) Close() error {
	var result error
	for _, f := range l.files {
		if err := f.Close(); err != nil {
			result = err
		}
	}
	return result
}

func acquireServeLock() (*serveStorageLease, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return nil, err
	}
	lease := &serveStorageLease{}
	for _, path := range []string{filepath.Join(dir, ".serve.lock"), runtimeLockPath()} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			_ = lease.Close()
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
		if err != nil {
			_ = lease.Close()
			return nil, err
		}
		lease.files = append(lease.files, f)
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = lease.Close()
			return nil, fmt.Errorf("another nknode serve holds %s: %w", path, err)
		}
	}
	return lease, nil
}
