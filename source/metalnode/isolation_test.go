package main

import "testing"

// Two nodes on one host share everything unless both of these are set apart.
//
// dataDir holds vms/, the rootfs template cache and state.json, and the
// reconciler removes directories under vms/ it does not recognise — so a shared
// dataDir means each node tears down the other's machines. The subnet prefix is
// worse still: every node allocates octets from its own in-memory view, so two
// nodes on one prefix hand the same 10.x.N.0/24 to different bridges and the
// second `ip addr add` loses.
//
// Both default to what the live node has always used, so an unset environment
// changes nothing.
func TestIsolationKnobs(t *testing.T) {
	t.Run("data dir defaults to the live path", func(t *testing.T) {
		t.Setenv("NAOKI_METALNODE_DATA_DIR", "")
		if got := dataDirFromEnv(); got != "/var/lib/naoki" {
			t.Fatalf("dataDirFromEnv() = %q, want /var/lib/naoki", got)
		}
	})
	t.Run("data dir is overridable", func(t *testing.T) {
		t.Setenv("NAOKI_METALNODE_DATA_DIR", "/var/lib/naoki-probe")
		if got := dataDirFromEnv(); got != "/var/lib/naoki-probe" {
			t.Fatalf("dataDirFromEnv() = %q", got)
		}
	})
	t.Run("subnet prefix defaults to the live range", func(t *testing.T) {
		t.Setenv("NAOKI_METALNODE_SUBNET_PREFIX", "")
		if got := subnetPrefix(); got != "10.57." {
			t.Fatalf("subnetPrefix() = %q, want 10.57.", got)
		}
	})
	t.Run("subnet prefix is overridable, with or without the trailing dot", func(t *testing.T) {
		for _, in := range []string{"10.58", "10.58."} {
			t.Setenv("NAOKI_METALNODE_SUBNET_PREFIX", in)
			if got := subnetPrefix(); got != "10.58." {
				t.Fatalf("subnetPrefix() with %q = %q, want 10.58.", in, got)
			}
		}
	})
}
