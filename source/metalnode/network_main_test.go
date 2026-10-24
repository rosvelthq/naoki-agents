package main

import (
	"os"
	"runtime"
	"testing"
)

// Network tests fake sudo through PATH; as root the direct path would run the
// real ip/iptables against the host instead.
func TestMain(m *testing.M) {
	networkEUID = func() int { return 1000 }
	if runtime.GOOS != "linux" {
		openProcessHandle = func(pid int) (processHandle, error) { return os.FindProcess(pid) }
	}
	dir, err := os.MkdirTemp("", "metalnode-network-locks-")
	if err != nil {
		panic(err)
	}
	hostNetworkLockDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
