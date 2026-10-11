package boot

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

// TestSynthesizeZeroConfigNaokifileIsDomainValid guards the invariant the boot
// path relies on: a repo with no NAOKIFILE gets a synthesized one that the
// domain accepts, so booting (and later agent promotion) never chokes on it.
func TestSynthesizeZeroConfigNaokifileIsDomainValid(t *testing.T) {
	n := SynthesizeZeroConfigNaokifile("web", 0, 0)

	if err := naokifile.Validate(n); err != nil {
		t.Fatalf("synthesized zero-config NAOKIFILE must be domain-valid: %v", err)
	}

	if n.Image.Base != UniversalDevBaseImage {
		t.Fatalf("base image = %q, want universal dev base %q", n.Image.Base, UniversalDevBaseImage)
	}
	if _, ok := n.Workflows.Scripts[naokifile.SetupScriptName]; !ok {
		t.Fatal("SETUP script missing")
	}
	if _, ok := n.Workflows.Scripts[naokifile.RunScriptName]; !ok {
		t.Fatal("RUN script missing")
	}

	// Ports must resolve to a single published binding so the preview endpoint
	// is reachable (host port != 0 → published to the host).
	ports, err := n.Image.ResolvedPorts()
	if err != nil {
		t.Fatalf("resolve ports: %v", err)
	}
	if len(ports) != 1 {
		t.Fatalf("want 1 port spec, got %d", len(ports))
	}
	if ports[0].HostPort == 0 {
		t.Fatal("host port must be published (non-zero) for a reachable preview")
	}
}

// TestSynthesizeZeroConfigNaokifileHonorsExplicitPorts verifies the caller can
// pin the host:container mapping it allocated for this environment.
func TestSynthesizeZeroConfigNaokifileHonorsExplicitPorts(t *testing.T) {
	n := SynthesizeZeroConfigNaokifile("api", 10007, 3000)

	if err := naokifile.Validate(n); err != nil {
		t.Fatalf("validate: %v", err)
	}
	primary, err := n.Image.PrimaryPort()
	if err != nil {
		t.Fatalf("primary port: %v", err)
	}
	if primary != 3000 {
		t.Fatalf("primary container port = %d, want 3000", primary)
	}
	host, err := n.Image.PublishedHostPortForPrimary()
	if err != nil {
		t.Fatalf("published host port: %v", err)
	}
	if host != 10007 {
		t.Fatalf("published host port = %d, want 10007", host)
	}
}
