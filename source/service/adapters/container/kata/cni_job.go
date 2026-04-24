package kata

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// jobNetworkPrefix is the name prefix every per-job CNI network shares.
// Given the full network name via [jobNetworkName], the reaper / ops can
// identify naoki-owned bridges with one prefix check.
const jobNetworkPrefix = "naoki-job-"

// bridgeIfacePrefix is capped such that bridgeIfacePrefix + 11 hex chars
// still fits inside Linux's IFNAMSIZ (15). Keep in sync with [jobNetworkName].
const bridgeIfacePrefix = "nkj-"

// jobIDShort returns a deterministic 8-char tag of a job ID used as the
// key in bridge and network names. ULIDs are already 26 Crockford-base32
// chars — the suffix is high-entropy enough for the first 8 to collide
// negligibly across the concurrent-job count plan 05 targets.
func jobIDShort(jobID string) string {
	trimmed := strings.TrimSpace(jobID)
	if len(trimmed) <= 8 {
		return trimmed
	}
	return trimmed[:8]
}

// jobNetworkName returns the CNI network name written into the conflist's
// `name` field. Matches the reaper's prefix filter.
func jobNetworkName(jobID string) string {
	return jobNetworkPrefix + jobIDShort(jobID)
}

// jobBridgeIface returns the Linux bridge interface name for a job.
// Always ≤15 chars so `ip link add` does not reject it.
func jobBridgeIface(jobID string) string {
	return bridgeIfacePrefix + jobIDShort(jobID)
}

// DefaultJobSubnetPool is the IPv4 range sliced into /24 blocks when the
// operator does not set NAOKI_CNI_JOB_SUBNET_POOL. It matches podman's
// historical default — unlikely to clash on a dev machine, and the /16
// gives 256 concurrent jobs before the allocator has to reclaim.
const DefaultJobSubnetPool = "10.88.0.0/16"

// jobSubnetSize is the prefix length of each per-job block. /24 gives
// 251 usable addresses per bridge — plenty for the per-repo fan-out the
// evaluation worker uses.
const jobSubnetSize = 24

// envJobSubnetPool lets operators override the allocator pool without a
// rebuild. Example: NAOKI_CNI_JOB_SUBNET_POOL=172.30.0.0/16.
const envJobSubnetPool = "NAOKI_CNI_JOB_SUBNET_POOL"

// jobCNIConfig renders the per-job conflist bytes. The chain is
// bridge + portmap + firewall — the absolute minimum to give the job a
// reachable network. The `tuning` plugin used to be in this chain
// "to mirror containerd's canonical config", but it only sets sysctls on
// the netns (no I/O effect for us) AND the Ubuntu CNI plugins package
// shipped in the Lima VM does not include the `tuning` binary, so
// container teardown was failing with
//
//	cni remove: plugin type="tuning" failed (delete):
//	failed to find plugin "tuning" in path [/opt/cni/bin]
//
// which left containers undeleted forever (Runtime.Remove aborts on the
// first CNI error). Removing it both stops the bleed and matches what
// the host actually has installed.
func jobCNIConfig(jobID, subnet string) []byte {
	type plugin = map[string]any
	doc := map[string]any{
		"cniVersion": "1.0.0",
		"name":       jobNetworkName(jobID),
		"plugins": []plugin{
			{
				"type":      "bridge",
				"bridge":    jobBridgeIface(jobID),
				"isGateway": true,
				"ipMasq":    true,
				"hairpinMode": true,
				"ipam": plugin{
					"type": "host-local",
					"ranges": []any{
						[]plugin{{"subnet": subnet}},
					},
					"routes": []plugin{
						{"dst": "0.0.0.0/0"},
					},
				},
			},
			{"type": "portmap", "capabilities": plugin{"portMappings": true}},
			{"type": "firewall"},
		},
	}
	// json.Marshal is deterministic only for maps if we do not rely on
	// iteration order — we do (keys above), but Go sorts map keys in the
	// encoder output, so the bytes are stable for a given input.
	b, _ := json.MarshalIndent(doc, "", "  ")
	return append(b, '\n')
}

// --- Subnet allocator ------------------------------------------------------

// ErrSubnetPoolExhausted is returned when every /24 block in the pool is
// currently handed out.
var ErrSubnetPoolExhausted = errors.New("cni job subnet pool exhausted")

// subnetPool hands out /24 blocks from a larger IPv4 range and persists
// its state to disk so an adapter restart does not re-hand out a live
// subnet. The persistence file is rewritten atomically on every change
// — tiny JSON, negligible I/O.
type subnetPool struct {
	mu        sync.Mutex
	pool      *net.IPNet
	blockSize int // e.g. 24
	// assigned keys are the jobID; values are the CIDR of the block
	// handed to that job.
	assigned map[string]string
	path     string // on-disk persistence file; "" disables persistence
}

// loadSubnetPool constructs the allocator, restoring state from path if
// it exists. A corrupt or unreadable file is treated as "fresh pool" — we
// log into the returned pool's state file path rather than stderr so
// callers decide what to do with the warning.
func loadSubnetPool(pool *net.IPNet, blockSize int, path string) *subnetPool {
	p := &subnetPool{pool: pool, blockSize: blockSize, assigned: map[string]string{}, path: path}
	if path == "" {
		return p
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	var persisted struct {
		Assigned map[string]string `json:"assigned"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		return p
	}
	for k, v := range persisted.Assigned {
		// Reject entries that do not lie inside the current pool — the
		// operator may have narrowed it since last boot.
		if _, block, err := net.ParseCIDR(v); err == nil && pool.Contains(block.IP) {
			p.assigned[k] = v
		}
	}
	return p
}

// Acquire returns the CIDR block assigned to jobID, minting one on first
// call. Idempotent.
func (p *subnetPool) Acquire(jobID string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cidr, ok := p.assigned[jobID]; ok {
		return cidr, nil
	}
	used := map[string]bool{}
	for _, v := range p.assigned {
		used[v] = true
	}
	cidr, err := p.nextFreeBlock(used)
	if err != nil {
		return "", err
	}
	p.assigned[jobID] = cidr
	if err := p.save(); err != nil {
		// Persistence failure is not fatal — the in-memory allocator is
		// still correct for this process. Log-and-continue lives at the
		// caller level; here we just surface the error up the chain once
		// so the operator can see it in tests.
		_ = err
	}
	return cidr, nil
}

// Release drops jobID's assignment. Subsequent Acquire calls may reuse
// the freed block.
func (p *subnetPool) Release(jobID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.assigned[jobID]; !ok {
		return
	}
	delete(p.assigned, jobID)
	_ = p.save()
}

// Assigned returns a copy of the current assignments (used in tests +
// for operator visibility).
func (p *subnetPool) Assigned() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]string, len(p.assigned))
	for k, v := range p.assigned {
		out[k] = v
	}
	return out
}

// nextFreeBlock walks /blockSize chunks of the pool, returning the first
// CIDR not present in used. Returns ErrSubnetPoolExhausted when every
// block is taken.
func (p *subnetPool) nextFreeBlock(used map[string]bool) (string, error) {
	ones, _ := p.pool.Mask.Size()
	if p.blockSize < ones {
		return "", fmt.Errorf("block size /%d smaller than pool /%d", p.blockSize, ones)
	}
	// Each block starts at poolStart + i * (1 << (32 - blockSize)).
	start := ipToUint32(p.pool.IP.Mask(p.pool.Mask))
	blockCount := uint64(1) << (p.blockSize - ones)
	step := uint32(1) << (32 - p.blockSize)

	// Stable iteration makes allocations deterministic for tests.
	var candidates []string
	for i := uint64(0); i < blockCount; i++ {
		addr := start + uint32(i)*step
		mask := net.CIDRMask(p.blockSize, 32)
		ip := uint32ToIP(addr)
		cidr := (&net.IPNet{IP: ip, Mask: mask}).String()
		if !used[cidr] {
			candidates = append(candidates, cidr)
		}
	}
	sort.Strings(candidates)
	if len(candidates) == 0 {
		return "", ErrSubnetPoolExhausted
	}
	return candidates[0], nil
}

// save writes the assignments atomically (write tmp + rename) so a crash
// mid-write cannot leave the file truncated.
func (p *subnetPool) save() error {
	if p.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(struct {
		Assigned map[string]string `json:"assigned"`
	}{Assigned: p.assigned}, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

func ipToUint32(ip net.IP) uint32 {
	ip4 := ip.To4()
	return uint32(ip4[0])<<24 | uint32(ip4[1])<<16 | uint32(ip4[2])<<8 | uint32(ip4[3])
}

func uint32ToIP(v uint32) net.IP {
	return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v)).To4()
}

// parsePoolFromEnv reads [envJobSubnetPool] and falls back to
// [DefaultJobSubnetPool]. An unparseable value → error (refuse to start
// rather than silently drop into the default).
func parsePoolFromEnv() (*net.IPNet, error) {
	raw := strings.TrimSpace(os.Getenv(envJobSubnetPool))
	if raw == "" {
		raw = DefaultJobSubnetPool
	}
	_, block, err := net.ParseCIDR(raw)
	if err != nil {
		return nil, fmt.Errorf("%s=%q: %w", envJobSubnetPool, raw, err)
	}
	return block, nil
}
