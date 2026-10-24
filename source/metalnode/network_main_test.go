package main

import (
	"os"
	"testing"
)

// Network tests fake sudo through PATH; as root the direct path would run the
// real ip/iptables against the host instead.
func TestMain(m *testing.M) {
	networkEUID = func() int { return 1000 }
	os.Exit(m.Run())
}
