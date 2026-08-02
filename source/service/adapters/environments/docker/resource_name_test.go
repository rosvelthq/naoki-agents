package docker

import "testing"

func TestResourceNamePrefix_defaultAndNormalize(t *testing.T) {
	r := &Runtime{cfg: Config{}}
	if got := r.resourceNamePrefix(); got != DefaultResourceNamePrefix {
		t.Fatalf("default prefix = %q, want %q", got, DefaultResourceNamePrefix)
	}
	if got := r.groupNetworkName("abc"); got != "njob-abc" {
		t.Fatalf("network = %q", got)
	}
	if got := r.groupContainerName("abc", "web"); got != "njob-abc-web" {
		t.Fatalf("container = %q", got)
	}

	r.cfg.ResourceNamePrefix = "nkfile"
	if got := r.resourceNamePrefix(); got != "nkfile-" {
		t.Fatalf("normalized prefix = %q", got)
	}
	if got := r.groupNetworkName("deadbeef"); got != "nkfile-deadbeef" {
		t.Fatalf("nkfile network = %q", got)
	}
	if got := r.groupContainerName("deadbeef", "gateway"); got != "nkfile-deadbeef-gateway" {
		t.Fatalf("nkfile container = %q", got)
	}
}
