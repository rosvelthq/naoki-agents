package boot

import (
	"testing"

	envshared "naokiagents/service/core/application/library/environments"
	resolveenv "naokiagents/service/core/application/services/projects"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/services/ecosystem"
)

// acmeLandingWorkspace mirrors a real NAOKIFILE: three service slugs on one unit,
// all three referenced by the workspace's own env. Only the first becomes the
// unit's name, so the other two exist only as DNS aliases.
//
// It is copied from acme-org/acme-landings rather than invented, because the
// alias question only looks academic until you see a file that depends on it.
func acmeLandingWorkspace() proclib.Workspace {
	return proclib.Workspace{
		Owner:     "acme-org",
		Name:      "acme-landings",
		ShortName: "acme-landings",
		Branch:    "main",
		Build:     &repoimagebuild.Build{Digest: "sha256:deadbeef"},
		Env:       &resolveenv.ResolvedRuntime{},
		Naoki: naokifile.Naokifile{
			Image: naokifile.Image{
				Ports: []string{
					"${nki.service.acme-site-landing.port}:8080",
					"${nki.service.acme-site-pro.port}:8080",
					"${nki.service.acme-site-red.port}:8080",
				},
			},
		},
	}
}

func declaring(caps ...ecosystem.Capability) ecosystem.Declaration {
	return ecosystem.Declaration{Driver: "test", Capabilities: caps}
}

func specFor(t *testing.T, decl ecosystem.Declaration) ecosystem.Unit {
	t.Helper()
	u := &UseCase{cfg: Config{EnvironmentDomain: "localhost", PublicBaseURL: "http://localhost"}}
	ws := acmeLandingWorkspace()
	specs, err := ws.Naoki.Image.ResolvedPorts()
	if err != nil {
		t.Fatalf("resolve ports: %v", err)
	}
	unitSpec, _, err := u.unitSpecFor(
		"env-1", "tkt-1", ws, "acme-site-landing",
		envshared.ServiceBinding{PortSpec: specs, RouteID: "route-1"},
		map[string]string{}, nil, "feature/x", decl,
	)
	if err != nil {
		t.Fatalf("unitSpecFor: %v", err)
	}
	return unitSpec
}

func TestPreviewBootRoundsFractionalCPUForWholeCPUDriver(t *testing.T) {
	u := &UseCase{cfg: Config{EnvironmentDomain: "localhost", PublicBaseURL: "http://localhost"}}
	ws := acmeLandingWorkspace()
	ws.Naoki.Workflows.Environment.CPU = "0.5"
	ports, err := ws.Naoki.Image.ResolvedPorts()
	if err != nil {
		t.Fatalf("resolve ports: %v", err)
	}
	got, _, err := u.unitSpecFor(
		"env-1", "tkt-1", ws, "acme-site-landing",
		envshared.ServiceBinding{PortSpec: ports, RouteID: "route-1"},
		map[string]string{}, nil, "feature/x", declaring(ecosystem.CapBridgeNet),
	)
	if err != nil {
		t.Fatalf("unitSpecFor: %v", err)
	}
	if got.Limits.CPUMillis != 1000 {
		t.Fatalf("CPU = %dm, want 1000m for CPU: 0.5 on a whole-vCPU driver", got.Limits.CPUMillis)
	}
}

// TestAliasesCarryTheSecondaryServiceSlugs is the finding, as a test. A driver
// with CapAliases is given every slug; the two that are not the unit's name exist
// only because of them.
func TestAliasesCarryTheSecondaryServiceSlugs(t *testing.T) {
	got := specFor(t, declaring(ecosystem.CapBridgeNet, ecosystem.CapAliases))
	want := map[string]bool{"acme-site-landing": true, "acme-site-pro": true, "acme-site-red": true}
	if len(got.Aliases) != len(want) {
		t.Fatalf("aliases = %v, want all three declared slugs", got.Aliases)
	}
	for _, a := range got.Aliases {
		if !want[a] {
			t.Errorf("unexpected alias %q", a)
		}
	}
}

// And a driver without it is asked for none, which is what happens today: the
// microVM mapper never reads Aliases and the wire has no field for them. The cost
// is that http://acme-site-pro:8080 does not resolve there, and this test is where that
// is written down rather than discovered.
func TestNoAliasesAskedOfADriverThatCannotCarryThem(t *testing.T) {
	got := specFor(t, declaring(ecosystem.CapBridgeNet))
	if len(got.Aliases) != 0 {
		t.Fatalf("aliases = %v; a driver that cannot carry them must not be asked", got.Aliases)
	}
}

// The keep-alive waits for the supervisor pid file. A unit that boots its own init
// needs nothing of the kind, and a driver that cannot carry the field would drop
// it anyway — so it is asked for exactly when it is honoured.
func TestBootCommandIsAskedForOnlyWhenItIsHonoured(t *testing.T) {
	with := specFor(t, declaring(ecosystem.CapBridgeNet, ecosystem.CapBootCommand))
	if len(with.Command) == 0 || with.WorkingDir == "" {
		t.Errorf("a driver that declares boot-command got Command=%v WorkingDir=%q", with.Command, with.WorkingDir)
	}

	without := specFor(t, declaring(ecosystem.CapBridgeNet))
	if len(without.Command) != 0 {
		t.Errorf("Command = %v; the driver cannot honour it", without.Command)
	}
	if without.WorkingDir != "" {
		t.Errorf("WorkingDir = %q; it travels with Command under one capability", without.WorkingDir)
	}
}

// Per-unit labels are what tell a human reading `docker ps` which repo a container
// belongs to. No selector filters on them, so losing them costs debuggability and
// not correctness — but losing them silently is still a loss.
func TestPerUnitLabelsAreAskedForOnlyWhenHonoured(t *testing.T) {
	with := specFor(t, declaring(ecosystem.CapBridgeNet, ecosystem.CapLabels))
	if with.Labels["naoki.repo_key"] != "acme-org/acme-landings" {
		t.Errorf("labels = %v, want the repo key", with.Labels)
	}
	if with.Labels["naoki.service"] != "acme-site-landing" {
		t.Errorf("labels = %v, want the service name", with.Labels)
	}

	without := specFor(t, declaring(ecosystem.CapBridgeNet))
	if len(without.Labels) != 0 {
		t.Errorf("labels = %v; the driver has nowhere to put them", without.Labels)
	}
}

// EnvironmentLabels are the ones that are actually selected on — the reaper lists
// by naoki.phase, teardown by naoki.environment_id — so they are ecosystem-wide
// and they must keep their exact spelling.
func TestEnvironmentLabelsKeepTheKeysThatAreSelectedOn(t *testing.T) {
	got := envshared.EnvironmentLabels("env-1")
	for k, want := range map[string]string{
		"naoki.environment_id": "env-1",
		"naoki.job_id":         "env-1",
		"naoki.phase":          "environment",
	} {
		if got[k] != want {
			t.Errorf("label %q = %q, want %q — teardown and the reaper select on these", k, got[k], want)
		}
	}
}
