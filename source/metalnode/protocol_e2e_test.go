package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/remote"
)

// This file is the end-to-end the migration plan asks for: nknode's real
// routing table and real handlers, stood up against httptest, driven by the
// contract's own remote driver. Everything crosses real serialization.
//
// What is stubbed is the machinery below the protocol — booting a microVM,
// wiring a bridge, writing hosts files — because none of that is the protocol.
// The handlers, the routes, the bodies and the codes are the real ones.

// nodeUnderTest stands the node up with its hardware replaced and returns a
// driver pointed at it.
func nodeUnderTest(t *testing.T, projectID string, boot func(ecosystem.WireUnitSpec) (ecosystem.WireUnit, error)) (*remote.Driver, *server) {
	t.Helper()

	// persistState writes here; keep it out of /var/lib/naoki.
	oldDataDir := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = oldDataDir })

	// A pre-existing project skips ensureJobBridge, which shells out to ip(8).
	p := &project{jobID: projectID, vms: make(map[string]*vm), subnetOctet: 7}
	s := &server{
		hostRAM:        fakeHostRAM,
		statFilesystem: fakeNodeFilesystem,
		projects:       map[string]*project{projectID: p},
		imageBuilds:    make(map[string]*pendingImageBuild),
		bootEnvironment: func(_ context.Context, proj *project, env ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
			unit, err := boot(env)
			if err != nil {
				return ecosystem.WireUnit{}, err
			}
			proj.mu.Lock()
			proj.vms[env.Name] = &vm{
				name:           env.Name,
				podIP:          unit.Host,
				containerPorts: append([]int(nil), unit.ContainerPorts...),
				publishedPorts: append([]int(nil), unit.PublishedPorts...),
			}
			proj.mu.Unlock()
			return unit, nil
		},
		refreshNetwork:     func(context.Context, *project) error { return nil },
		configureHostFiles: func(context.Context, *project) {},
	}

	srv := httptest.NewServer(s.routes())
	t.Cleanup(srv.Close)

	driver, err := remote.New(srv.URL)
	if err != nil {
		t.Fatalf("remote.New: %v", err)
	}
	return driver, s
}

func bootsFine(env ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
	ports := make([]int, 0, len(env.Ports))
	for _, p := range env.Ports {
		ports = append(ports, p.Port)
	}
	return ecosystem.WireUnit{
		Name:           env.Name,
		Host:           "10.57.7.3",
		Ports:          ports,
		ContainerPorts: ports,
		Status:         ecosystem.WireStatusRunning,
	}, nil
}

func agentSpec() ecosystem.Spec {
	return ecosystem.Spec{
		Name: "job-e2e",
		TTL:  30 * time.Minute,
		Units: []ecosystem.Unit{{
			Name:   "agent",
			Image:  "ghcr.io/rosvelthq/naoki-agent:1.4.2",
			Net:    ecosystem.NetBridge,
			Ports:  []ecosystem.Port{{Port: 8080}},
			Limits: ecosystem.Limits{CPUMillis: 2000, MemoryMiB: 2048},
		}},
	}
}

// TestProtocolE2E_ProvisionInspectDestroy drives the three verbs against the
// real handlers.
func TestProtocolE2E_ProvisionInspectDestroy(t *testing.T) {
	remote, _ := nodeUnderTest(t, "job-e2e", bootsFine)
	ctx := context.Background()

	got, err := remote.Provision(ctx, agentSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if got.Ref != "job-e2e" || got.Status != ecosystem.StatusActive {
		t.Fatalf("provisioned = %+v", got)
	}
	unit, ok := got.Unit("agent")
	if !ok {
		t.Fatalf("no unit named agent: %+v", got.Units)
	}
	if unit.Ref != "job-e2e:agent" {
		t.Errorf("unit ref = %q", unit.Ref)
	}
	if unit.Address.Host != "10.57.7.3" {
		t.Errorf("host = %q", unit.Address.Host)
	}
	if len(unit.Address.Ports) != 1 || unit.Address.Ports[0].UnitPort != 8080 {
		t.Errorf("ports = %+v", unit.Address.Ports)
	}

	back, err := remote.Inspect(ctx, got.Ref)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if _, ok := back.Unit("agent"); !ok {
		t.Errorf("inspect lost the unit: %+v", back.Units)
	}

	if err := remote.Destroy(ctx, got.Ref); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	// Destroying what is already gone is not an error.
	if err := remote.Destroy(ctx, got.Ref); err != nil {
		t.Fatalf("Destroy is not idempotent: %v", err)
	}
	if _, err := remote.Inspect(ctx, got.Ref); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("after destroy, Inspect = %v, want NOT_FOUND", err)
	}
}

// TestProtocolE2E_FailedBootArrivesAsAnErrorWithItsCode is the trap this
// protocol sets: the node answers a failed provision with HTTP 202. Without a
// code in the body there is nothing for a caller to branch on, because the
// status line says the request was accepted.
func TestProtocolE2E_FailedBootArrivesAsAnErrorWithItsCode(t *testing.T) {
	remote, _ := nodeUnderTest(t, "job-e2e", func(ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
		return ecosystem.WireUnit{}, errors.New("kernel did not boot")
	})

	got, err := remote.Provision(context.Background(), agentSpec())
	if err == nil {
		t.Fatal("a failed boot must fail the call")
	}
	if !ecosystem.IsCode(err, ecosystem.CodeInternal) {
		t.Fatalf("code = %q, want INTERNAL (err: %v)", ecosystem.CodeOf(err), err)
	}
	if got.Ref != "job-e2e" {
		t.Errorf("ref on failure = %q: an indeterminate outcome must stay reconcilable", got.Ref)
	}
	if len(got.Units) != 0 {
		t.Errorf("a failed call must report no units: %+v", got.Units)
	}
}

// TestProtocolE2E_FailedBootBodyCarriesTheCodeField asserts the bytes, not the
// decoded code.
//
// It exists because INTERNAL is also what a *missing* code decodes to, so
// asserting IsCode(err, CodeInternal) above would pass just as happily against
// a node that emits no code at all. The only way to prove the field travels is
// to look at the body.
func TestProtocolE2E_FailedBootBodyCarriesTheCodeField(t *testing.T) {
	_, s := nodeUnderTest(t, "job-e2e", func(ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
		return ecosystem.WireUnit{}, errors.New("kernel did not boot")
	})
	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	resp, err := http.Post(
		srv.URL+"/v1/projects/job-e2e/environments",
		"application/json",
		bytes.NewReader([]byte(`{"environments":[{"name":"agent","image":"x"}],"ttlMinutes":0}`)),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// The status line says accepted. That is the whole problem.
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202: this test is about the 202-says-failed path", resp.StatusCode)
	}

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != string(ecosystem.WireStatusFailed) {
		t.Fatalf("status field = %v, want failed", body["status"])
	}
	code, present := body["code"]
	if !present {
		t.Fatal("the body has no code field: a caller reading a 202 has nothing to branch on")
	}
	if code != string(ecosystem.CodeInternal) {
		t.Errorf("code = %v, want INTERNAL", code)
	}

	units, _ := body["environments"].([]any)
	if len(units) != 1 {
		t.Fatalf("environments = %v", body["environments"])
	}
	unit, _ := units[0].(map[string]any)
	if _, present := unit["code"]; !present {
		t.Error("the failed unit carries no code")
	}
	if unit["error"] == nil || unit["error"] == "" {
		t.Error("the failed unit carries no reason for a human")
	}
}

// TestProtocolE2E_NotFoundSurvivesTheWire: a 404 from the real handler has to
// reach the caller as a code, not as a status a caller has to guess about.
func TestProtocolE2E_NotFoundSurvivesTheWire(t *testing.T) {
	remote, _ := nodeUnderTest(t, "job-e2e", bootsFine)
	ctx := context.Background()

	if _, err := remote.Inspect(ctx, "no-such-project"); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Errorf("Inspect: code = %q, want NOT_FOUND", ecosystem.CodeOf(err))
	}
	// A project that exists but has no such unit.
	if _, err := remote.Exec(ctx, "job-e2e:ghost", ecosystem.Command{Argv: []string{"/bin/true"}}); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Errorf("Exec: code = %q, want NOT_FOUND", ecosystem.CodeOf(err))
	}
	if _, err := remote.Exec(ctx, "nope:agent", ecosystem.Command{Argv: []string{"/bin/true"}}); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Errorf("Exec on a missing project: code = %q, want NOT_FOUND", ecosystem.CodeOf(err))
	}
}

// TestProtocolE2E_RunIsNotATool covers the one tool nknode refuses itself: "run"
// is deliberately absent so arbitrary commands can only go through /exec. Every
// other name is forwarded to nkpod, which owns the allowlist — so this is the
// only tool refusal reachable without a live pod.
//
// It matters because the refusal arrives as a 404, and 404 already means "that
// project is gone". Only the code separates the two.
func TestProtocolE2E_RunIsNotATool(t *testing.T) {
	remote, _ := nodeUnderTest(t, "job-e2e", bootsFine)
	ctx := context.Background()

	if _, err := remote.Provision(ctx, agentSpec()); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	_, err := remote.RunTool(ctx, "job-e2e:agent", "run", nil)
	if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("code = %q, want UNSUPPORTED (err: %v)", ecosystem.CodeOf(err), err)
	}
	// The same endpoint, the same 404, a different meaning: a tool call against
	// an ecosystem that is gone must not read as a missing feature, or the
	// caller degrades instead of reconciling.
	_, err = remote.RunTool(ctx, "no-such-project:agent", "list_dir", nil)
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("a tool call on a missing project: code = %q, want NOT_FOUND (err: %v)",
			ecosystem.CodeOf(err), err)
	}
	if _, err := remote.Inspect(ctx, "no-such-project"); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("a 404 that is a missing project must not read as UNSUPPORTED: %v", err)
	}
}

// TestProtocolE2E_MalformedRequestIsCodedInvalid goes around the driver on
// purpose: the driver refuses these locally, so the only way to see the
// handler's own answer is to send the bytes by hand.
func TestProtocolE2E_MalformedRequestIsCodedInvalid(t *testing.T) {
	remote, s := nodeUnderTest(t, "job-e2e", bootsFine)
	_ = remote
	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	cases := []struct {
		name string
		body string
		want ecosystem.Code
	}{
		{"no units", `{"environments":[],"ttlMinutes":0}`, ecosystem.CodeInvalid},
		{"not json", `{`, ecosystem.CodeInvalid},
		{"unit with no name", `{"environments":[{"name":"","image":"x"}]}`, ecosystem.CodeInvalid},
		{"duplicate units", `{"environments":[{"name":"a","image":"x"},{"name":"a","image":"x"}]}`, ecosystem.CodeInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(
				srv.URL+"/v1/projects/job-e2e/environments",
				"application/json",
				bytes.NewReader([]byte(tc.body)),
			)
			if err != nil {
				t.Fatalf("post: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			var wire ecosystem.WireError
			if err := json.NewDecoder(resp.Body).Decode(&wire); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if wire.Code != tc.want {
				t.Errorf("code = %q, want %q (HTTP %d)", wire.Code, tc.want, resp.StatusCode)
			}
			if wire.Message == "" {
				t.Error("the message a human reads was dropped")
			}
			// Err maps the body back to the same code a driver would branch on.
			if !ecosystem.IsCode(wire.Err("Provision"), tc.want) {
				t.Errorf("round trip lost the code")
			}
		})
	}
}
