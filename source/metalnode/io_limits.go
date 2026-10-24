package main

import (
	"log"
	"os"
	"strconv"
	"strings"
)

// Generous per-VM ceilings: normal builds and services never reach them, but
// one VM cannot take the whole node's disk or uplink from everyone else. The
// reference node has a 1 Gbit/s NIC and NVMe RAID1 good for several GB/s.
const (
	defaultVMDiskMBps  = 1000
	defaultVMDiskIOPS  = 50000
	defaultVMNetMbitps = 500
)

func ioLimit(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Printf("invalid %s %q: expected a non-negative integer (0 disables); using %d", key, v, def)
		return def
	}
	return n
}

// Token buckets refill every second; the one-time burst lets a short spike
// (a boot, a package extraction) run at device speed before the cap applies.
func bucket(perSecond int) map[string]any {
	return map[string]any{"size": perSecond, "one_time_burst": 2 * perSecond, "refill_time": 1000}
}

// applyIOLimits adds Firecracker rate limiters to every drive and interface.
// NAOKI_VM_DISK_MBPS, NAOKI_VM_DISK_IOPS and NAOKI_VM_NET_MBITPS override the
// defaults; 0 disables that limit.
func applyIOLimits(cfg map[string]any) {
	diskBytes := ioLimit("NAOKI_VM_DISK_MBPS", defaultVMDiskMBps) * 1_000_000
	diskOps := ioLimit("NAOKI_VM_DISK_IOPS", defaultVMDiskIOPS)
	netBytes := ioLimit("NAOKI_VM_NET_MBITPS", defaultVMNetMbitps) * 1_000_000 / 8
	disk := map[string]any{}
	if diskBytes > 0 {
		disk["bandwidth"] = bucket(diskBytes)
	}
	if diskOps > 0 {
		disk["ops"] = bucket(diskOps)
	}
	if drives, ok := cfg["drives"].([]any); ok && len(disk) > 0 {
		for _, item := range drives {
			if drive, ok := item.(map[string]any); ok {
				drive["rate_limiter"] = disk
			}
		}
	}
	if ifaces, ok := cfg["network-interfaces"].([]any); ok && netBytes > 0 {
		for _, item := range ifaces {
			if iface, ok := item.(map[string]any); ok {
				iface["rx_rate_limiter"] = map[string]any{"bandwidth": bucket(netBytes)}
				iface["tx_rate_limiter"] = map[string]any{"bandwidth": bucket(netBytes)}
			}
		}
	}
}
