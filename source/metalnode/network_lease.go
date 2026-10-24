package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
)

// Host peers must use the same lock namespace, independent of data/state paths.
var hostNetworkLockDir = "/run/lock/naoki-metalnode"

func lockHostNetwork(keys ...string) ([]*os.File, error) {
	if err := ensureHostLockDir(hostNetworkLockDir); err != nil {
		return nil, err
	}
	slices.Sort(keys)
	var locks []*os.File
	for _, key := range slices.Compact(keys) {
		if key == "" {
			continue
		}
		name := fmt.Sprintf("%x.lock", sha256.Sum256([]byte(key)))
		f, err := os.OpenFile(filepath.Join(hostNetworkLockDir, name), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			releaseNetworkLocks(locks)
			return nil, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			releaseNetworkLocks(locks)
			return nil, fmt.Errorf("network resource %s is leased: %w", key, err)
		}
		locks = append(locks, f)
	}
	return locks, nil
}

func releaseNetworkLocks(locks []*os.File) {
	for _, f := range locks {
		_ = f.Close()
	}
}

// bridgeEgressLease owns one bridge/subnet generation through teardown. Its
// host leases exclude peer installers and legacy GC until subnet release.
type bridgeEgressLease struct {
	bridge, subnet, generation string
	adopted                    bool
	locks                      []*os.File
	once                       sync.Once
}

func acquireBridgeEgress(bridge, subnet string) (*bridgeEgressLease, error) {
	keys := []string{"bridge:" + bridge}
	if subnet != "" {
		keys = append(keys, "subnet:"+subnet)
	}
	locks, err := lockHostNetwork(keys...)
	if err != nil {
		return nil, err
	}
	return &bridgeEgressLease{bridge: bridge, subnet: subnet, generation: fmt.Sprintf("%x", rand.Text()), locks: locks}, nil
}

func (l *bridgeEgressLease) release() {
	if l != nil {
		l.once.Do(func() { releaseNetworkLocks(l.locks) })
	}
}

func (l *bridgeEgressLease) comment() string {
	return "naoki-egress:" + l.bridge + ":" + l.subnet + ":" + l.generation
}
