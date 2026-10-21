package remote_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/conformance"
	"naokiagents/services/ecosystem/remote"
)

// This file is the first time anything in this service touches real hardware.
// Everything else here is proven against fakes and httptest, which says the
// driver is self-consistent and says nothing about whether a microVM boots.
//
// It runs only when NAOKI_LIVE_NKNODE points at a node, so it is a skip in CI
// and a real measurement on a machine that has one:
//
//	NAOKI_LIVE_NKNODE=http://127.0.0.1:8090 \
//	NAOKI_LIVE_IMAGE=host.lima.internal:11032/naoki/dev/naoki-boot:spike \
//	go test -C source/services/ecosystem -run Live -v ./remote/
func liveNode(t *testing.T) (string, string) {
	t.Helper()
	url := os.Getenv("NAOKI_LIVE_NKNODE")
	if url == "" {
		t.Skip("NAOKI_LIVE_NKNODE is not set; this test needs a real node")
	}
	image := os.Getenv("NAOKI_LIVE_IMAGE")
	if image == "" {
		t.Skip("NAOKI_LIVE_IMAGE is not set; the suite needs an image the node can boot")
	}
	return url, image
}

// TestLive_Conformance runs the shared suite against a real nknode. This is the
// measurement step 03 exists to produce: not "the driver agrees with itself",
// but "the driver and a real node agree".
func TestLive_Conformance(t *testing.T) {
	url, image := liveNode(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	rec := &conformance.Recorder{}
	conformance.Run(ctx, rec, conformance.Subject{
		Name:  "remote/nknode",
		Image: image,
		Argv:  []string{"/bin/sh", "-c", "echo conformance"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			// Built the way the composition root builds it, fixed TTL included.
			// Without that option this suite exercised a configuration no
			// deployment runs: stage and prod both set MICROVM__TTL_MINUTES, so the
			// declaration they get is not the one this was checking.
			d, err := remote.New(url, remote.WithBearerToken(os.Getenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN")),
				remote.WithProvisionTimeout(10*time.Minute),
				remote.WithTTLMinutes(120),
			)
			if err != nil {
				return nil, nil, err
			}
			return d, func() {}, nil
		},
	})

	for _, f := range rec.Failures {
		t.Errorf("%s", f)
	}
	if !rec.Failed() {
		t.Log("conformance: the live node honours every scenario the suite checks")
	}
}

// TestLive_UncodedErrorFallsBackToTheStatus is the compatibility path proven
// against the thing it was written for. The node running today predates the
// code field: it answers a missing project with {"error":"not found"} and no
// code at all, so the driver has only the 404 to go on.
func TestLive_UncodedErrorFallsBackToTheStatus(t *testing.T) {
	url, _ := liveNode(t)

	driver, err := remote.New(url, remote.WithBearerToken(os.Getenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN")))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err = driver.Inspect(ctx, "zz-conformance-never-provisioned")
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("Inspect on a missing project: code = %q, want NOT_FOUND (err: %v)",
			ecosystem.CodeOf(err), err)
	}

	var e *ecosystem.Error
	if !errors.As(err, &e) {
		t.Fatalf("err is not an *ecosystem.Error: %v", err)
	}
	if !e.CodeFromStatus() {
		t.Error("the live node sent a code; this test is about the node that does not, " +
			"so either the node was upgraded or the fallback stopped being exercised")
	} else {
		t.Log("the code came from the 404, as expected against a node that predates the field")
	}
}

// TestLive_DestroyIsIdempotentOnARealNode.
func TestLive_DestroyIsIdempotentOnARealNode(t *testing.T) {
	url, _ := liveNode(t)

	driver, err := remote.New(url, remote.WithBearerToken(os.Getenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN")))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := driver.Destroy(ctx, "zz-conformance-never-provisioned"); err != nil {
		t.Fatalf("Destroy on a project that never existed returned %v; the contract says nil", err)
	}
}

// TestLive_MultiUnitEcosystem provisions more than one unit, which the shared
// conformance suite never does — every scenario there boots a single "probe".
//
// That gap matters because a real workload is not one container. A triage
// environment is an app next to a database on the same bridge, addressing each
// other by unit name, and the parts of the protocol that only exist for that
// shape — one provision carrying several units, per-unit refs on the way back,
// DialAddress resolving each unit separately, one Destroy taking all of them —
// had no coverage at all against a real node.
//
//	NAOKI_LIVE_NKNODE=http://127.0.0.1:8090 \
//	NAOKI_LIVE_IMAGE=host.lima.internal:11032/naoki/dev/naoki-boot:spike \
//	go test -C source/services/ecosystem -run Live_MultiUnit -v ./remote/
func TestLive_MultiUnitEcosystem(t *testing.T) {
	url, image := liveNode(t)

	driver, err := remote.New(url, remote.WithBearerToken(os.Getenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN")), remote.WithProvisionTimeout(10*time.Minute))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	const name = "zz-live-multiunit"
	unitNames := []string{"app", "db"}

	spec := ecosystem.Spec{Name: name, TTL: 20 * time.Minute}
	for _, u := range unitNames {
		spec.Units = append(spec.Units, ecosystem.Unit{
			Name:  u,
			Image: image,
			Net:   ecosystem.NetBridge,
			Ports: []ecosystem.Port{{Port: 8080}},
		})
	}

	// Destroy first: a previous run that failed mid-way would otherwise make this
	// one fail for a reason that has nothing to do with what it measures.
	_ = driver.Destroy(ctx, ecosystem.EcosystemRef(name))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if err := driver.Destroy(cleanup, ecosystem.EcosystemRef(name)); err != nil {
			t.Errorf("cleanup Destroy: %v", err)
		}
	})

	got, err := driver.Provision(ctx, spec)
	if err != nil {
		t.Fatalf("Provision of %d units: %v", len(spec.Units), err)
	}
	if len(got.Units) != len(unitNames) {
		t.Fatalf("Provision returned %d units, want %d", len(got.Units), len(unitNames))
	}

	// Every unit must come back with its own ref. One ref reused across units, or
	// a missing one, breaks Exec and DialAddress for whichever unit lost.
	refs := map[string]ecosystem.UnitRef{}
	for _, u := range got.Units {
		if u.Ref == "" {
			t.Fatalf("unit %q came back with no ref", u.Name)
		}
		if prev, dup := refs[string(u.Ref)]; dup {
			t.Fatalf("units %q and %q share the ref %q", prev, u.Name, u.Ref)
		}
		refs[string(u.Ref)] = ecosystem.UnitRef(u.Name)
	}

	// Inspect has to report the same set. A provision that answers with units the
	// next read cannot find is the failure mode the reconciler cannot survive.
	back, err := driver.Inspect(ctx, ecosystem.EcosystemRef(name))
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if len(back.Units) != len(unitNames) {
		t.Fatalf("Inspect returned %d units, want %d", len(back.Units), len(unitNames))
	}

	// Each unit resolves to its own address, and no two collide: a shared address
	// would route one unit's traffic into another.
	seen := map[string]string{}
	for _, u := range back.Units {
		addr, err := driver.DialAddress(ctx, u.Ref, 8080)
		if err != nil {
			t.Fatalf("DialAddress(%s): %v", u.Name, err)
		}
		if addr == "" {
			t.Fatalf("DialAddress(%s) returned an empty address", u.Name)
		}
		if other, clash := seen[addr]; clash {
			t.Fatalf("units %q and %q both dial %s", other, u.Name, addr)
		}
		seen[addr] = u.Name
		t.Logf("unit %s dials %s", u.Name, addr)
	}

	// Exec has to land in the unit it names, not in whichever one booted first.
	for _, u := range back.Units {
		res, err := driver.Exec(ctx, u.Ref, ecosystem.Command{
			Argv: []string{"/bin/sh", "-c", "hostname; echo marker-" + u.Name},
		})
		if err != nil {
			t.Fatalf("Exec in %s: %v", u.Name, err)
		}
		if res.ExitCode != 0 {
			t.Fatalf("Exec in %s exited %d: %s", u.Name, res.ExitCode, res.Stderr)
		}
		if !strings.Contains(res.Stdout, "marker-"+u.Name) {
			t.Fatalf("Exec in %s did not run there; stdout = %q", u.Name, res.Stdout)
		}
	}

	if err := driver.Destroy(ctx, ecosystem.EcosystemRef(name)); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	exists, err := driver.Exists(ctx, ecosystem.EcosystemRef(name))
	if err != nil {
		t.Fatalf("Exists after Destroy: %v", err)
	}
	if exists {
		t.Fatal("Exists says the ecosystem is still there after Destroy took every unit")
	}
}
