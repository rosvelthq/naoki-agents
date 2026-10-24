package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// liveVM is a Firecracker instance discovered from the host (not from state.json).
type liveVM struct {
	process          *watchedVMM
	DiskBackend      string
	ControlTransport string
	Jail             *vmJail
	JobID            string
	Name             string
	VmDir            string
	CfgPath          string
	Tap              string
	PodIP            string
	Gateway          string
	FcPID            int
	Rootfs           string
	Bridge           string
}

// readCmdline returns the NUL-separated cmdline for pid (Linux /proc).
// Overridable in tests.
var readCmdline = func(pid int) (string, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// listProcPIDs lists numeric PIDs under /proc. Overridable in tests.
var listProcPIDs = func() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 0 {
			continue
		}
		out = append(out, pid)
	}
	return out, nil
}

// bridgeMasterOfTap returns the bridge name mastering tap via sysfs.
var bridgeMasterOfTap = func(tap string) string {
	if strings.TrimSpace(tap) == "" {
		return ""
	}
	target, err := os.Readlink(filepath.Join("/sys/class/net", tap, "master"))
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

// firecrackerCmdlineMatch reports whether cmdline is a Firecracker process for
// the given VM directory (or any Firecracker when vmDir is empty).
func firecrackerCmdlineMatch(cmdline, vmDir string) bool {
	norm := strings.ReplaceAll(cmdline, "\x00", " ")
	lower := strings.ToLower(norm)
	if !strings.Contains(lower, "firecracker") {
		return false
	}
	if strings.TrimSpace(vmDir) == "" {
		return true
	}
	return strings.Contains(norm, vmDir)
}

func isFirecrackerPID(pid int, vmDir string) bool {
	if pid <= 0 || !processAlive(pid) {
		return false
	}
	cmdline, err := readCmdline(pid)
	if err != nil {
		return false
	}
	j, err := readVMJail(vmDir)
	if err != nil {
		return false
	}
	if j != nil {
		return jailedProcessMatch(pid, cmdline, j)
	}
	return firecrackerCmdlineMatch(cmdline, vmDir)
}

func findFirecrackerPIDForConfig(cfgPath string) int {
	cfgPath = filepath.Clean(cfgPath)
	pids, err := listProcPIDs()
	if err != nil {
		return 0
	}
	for _, pid := range pids {
		cmdline, err := readCmdline(pid)
		if err != nil {
			continue
		}
		norm := strings.ReplaceAll(cmdline, "\x00", " ")
		if !firecrackerCmdlineMatch(norm, "") {
			continue
		}
		if strings.Contains(norm, cfgPath) || strings.Contains(norm, filepath.Dir(cfgPath)) {
			if processAlive(pid) {
				return pid
			}
		}
	}
	return 0
}

type fcConfigFile struct {
	Vsock      json.RawMessage `json:"vsock"`
	BootSource struct {
		BootArgs   string `json:"boot_args"`
		InitrdPath string `json:"initrd_path"`
	} `json:"boot-source"`
	NetworkInterfaces []struct {
		HostDevName string `json:"host_dev_name"`
	} `json:"network-interfaces"`
	Drives []struct {
		DriveID    string `json:"drive_id"`
		PathOnHost string `json:"path_on_host"`
	} `json:"drives"`
}

func parseFCConfig(path string) (tap, podIP, gateway, rootfs string, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", "", "", err
	}
	var cfg fcConfigFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", "", "", "", err
	}
	if len(cfg.NetworkInterfaces) > 0 {
		tap = strings.TrimSpace(cfg.NetworkInterfaces[0].HostDevName)
	}
	podIP, gateway = parseBootIP(cfg.BootSource.BootArgs)
	for _, d := range cfg.Drives {
		if d.DriveID == "rootfs" || strings.HasSuffix(d.PathOnHost, "rootfs.ext4") {
			rootfs = d.PathOnHost
			break
		}
	}
	return tap, podIP, gateway, rootfs, nil
}

// Presence of a vsock device is authoritative even if the endpoint is broken:
// such a VM must never be retried over its network interface.
func configControlTransport(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var cfg fcConfigFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", err
	}
	if len(cfg.Vsock) != 0 && string(cfg.Vsock) != "null" {
		return controlVsock, nil
	}
	return "", nil
}

// parseBootIP extracts guest IP and gateway from Firecracker boot_args
// (`ip=<guest>::<gw>:255.255.255.0`).
func parseBootIP(bootArgs string) (podIP, gateway string) {
	for _, field := range strings.Fields(bootArgs) {
		if !strings.HasPrefix(field, "ip=") {
			continue
		}
		rest := strings.TrimPrefix(field, "ip=")
		parts := strings.Split(rest, ":")
		// guest::gw:netmask → ["guest", "", "gw", "netmask"]
		if len(parts) >= 1 {
			podIP = parts[0]
		}
		if len(parts) >= 3 {
			gateway = parts[2]
		}
		return podIP, gateway
	}
	return "", ""
}

func subnetOctetFromGateway(gateway string) int {
	parts := strings.Split(strings.TrimSpace(gateway), ".")
	if len(parts) != 4 {
		return 0
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil || n < 1 || n > 250 {
		return 0
	}
	return n
}

func nextPodHostFromIP(podIP string) int {
	parts := strings.Split(strings.TrimSpace(podIP), ".")
	if len(parts) != 4 {
		return 2
	}
	n, err := strconv.Atoi(parts[3])
	if err != nil || n < 1 {
		return 2
	}
	return n + 1
}

// discoverLiveVMs scans dataDir/vms for Firecracker configs and matching PIDs.
// Firecracker processes are the runtime source of truth. An error means
// discovery could not run safely (e.g. /proc unreadable); callers must not GC.
func discoverLiveVMs(vmRoot string) ([]liveVM, error) {
	var pinned []*processRef
	completed := false
	defer func() {
		if !completed {
			for _, ref := range pinned {
				ref.release()
			}
		}
	}()
	jails, err := allJails()
	if err != nil {
		return nil, err
	}
	if _, err := jailUIDs(jails); err != nil {
		return nil, err
	}
	// Discover reserved jails even if their vmDir/config was lost. Such a live
	// runtime cannot safely be adopted or collected: preserve it for repair.
	for _, j := range jails {
		pid, err := findJailedPID(j)
		if err != nil {
			return nil, err
		}
		if pid > 0 {
			tap, ip, _, _, err := parseFCConfig(filepath.Join(j.VMDir, "config.json"))
			if err != nil || tap == "" || ip == "" || !checkLinkExists(tap) {
				return nil, fmt.Errorf("live jail %s has missing/invalid config or TAP: %v", j.ID, err)
			}
		}
	}

	if _, err := listProcPIDs(); err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	entries, err := os.ReadDir(vmRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []liveVM
	for _, jobEnt := range entries {
		if !jobEnt.IsDir() {
			continue
		}
		jobID := jobEnt.Name()
		jobDir := filepath.Join(vmRoot, jobID)
		envs, err := os.ReadDir(jobDir)
		if err != nil {
			continue
		}
		for _, envEnt := range envs {
			if !envEnt.IsDir() {
				continue
			}
			name := envEnt.Name()
			vmDir := filepath.Clean(filepath.Join(jobDir, name))
			cfgPath := filepath.Join(vmDir, "config.json")
			if _, err := os.Stat(cfgPath); err != nil {
				continue
			}
			tap, podIP, gateway, rootfs, err := parseFCConfig(cfgPath)
			if err != nil || tap == "" || podIP == "" || !runtimeTapOwned(tap) {
				continue
			}
			jail, err := readVMJail(vmDir)
			if err != nil {
				return nil, err
			}
			pid := 0
			if jail == nil {
				pid = findFirecrackerPIDForConfig(cfgPath)
			} else {
				pid, err = findJailedPID(jail)
				if err != nil {
					return nil, err
				}
				rootfs = filepath.Join(vmDir, "rootfs.ext4")
			}
			if pid <= 0 || !isFirecrackerPID(pid, vmDir) {
				continue
			}
			if !checkLinkExists(tap) {
				continue
			}
			bridge := bridgeMasterOfTap(tap)
			if bridge != "" && !isNodeBridge(bridge) {
				continue
			}
			transport, err := configControlTransport(cfgPath)
			if err != nil {
				return nil, err
			}
			backend, err := configDiskBackend(cfgPath)
			if err != nil {
				return nil, err
			}
			ref, err := pinFirecracker(pid, vmDir)
			if err != nil {
				continue
			}
			pinned = append(pinned, ref)
			out = append(out, liveVM{
				process:          &watchedVMM{process: ref},
				DiskBackend:      backend,
				ControlTransport: transport,
				Jail:             jail,
				JobID:            jobID,
				Name:             name,
				VmDir:            vmDir,
				CfgPath:          cfgPath,
				Tap:              tap,
				PodIP:            podIP,
				Gateway:          gateway,
				FcPID:            pid,
				Rootfs:           rootfs,
				Bridge:           bridge,
			})
		}
	}
	completed = true
	return out, nil
}

func liveVMKey(jobID, name string) string {
	return jobID + "\x00" + name
}

func durableFromLive(v liveVM) durableVM {
	return durableVM{
		process:          v.process,
		Jail:             v.Jail,
		DiskBackend:      v.DiskBackend,
		ControlTransport: v.ControlTransport,
		Name:             v.Name,
		Tap:              v.Tap,
		PodIP:            v.PodIP,
		FcPID:            v.FcPID,
		VmDir:            v.VmDir,
		Rootfs:           v.Rootfs,
		Image:            "",
		ContainerPorts:   nil,
		PublishedPorts:   nil,
	}
}

func durableProjectFromLive(jobID string, vms []liveVM) durableProject {
	dp := durableProject{
		JobID: jobID,
		VMs:   make(map[string]durableVM, len(vms)),
	}
	maxHost := 1
	for _, v := range vms {
		if dp.Bridge == "" {
			dp.Bridge = v.Bridge
		}
		if dp.Gateway == "" {
			dp.Gateway = v.Gateway
		}
		if dp.SubnetOctet == 0 {
			dp.SubnetOctet = subnetOctetFromGateway(v.Gateway)
		}
		dp.VMs[v.Name] = durableFromLive(v)
		if h := nextPodHostFromIP(v.PodIP); h > maxHost {
			maxHost = h
		}
	}
	dp.NextPodHost = maxHost
	if dp.NextPodHost < 2 {
		dp.NextPodHost = 2
	}
	return dp
}

func configDiskBackend(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var cfg fcConfigFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", err
	}
	for _, arg := range strings.Fields(cfg.BootSource.BootArgs) {
		if arg == "naoki.mode=boot" && cfg.BootSource.InitrdPath != "" {
			return guestDisksBackend, nil
		}
	}
	return "", nil // Pre-migration discovery/state remains byte-compatible.
}
