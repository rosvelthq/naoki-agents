package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/transport"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(req *http.Request) (*http.Response, error) { return f(req) }

// fakeNode serves the nknode protocol the way the real one serves it, including
// the parts that are easy to get wrong: a failed provision answers HTTP 202
// with a body that says "failed", and every error body names its field "error".
type fakeNode struct {
	t *testing.T

	provisionStatus int
	provisionBody   any

	execBody any

	// calls counts requests, so a test can assert that a refusal never reached
	// the wire at all.
	calls int

	// lastProvision is the raw body of the last provision request.
	lastProvision []byte

	// lastExec is the raw body of the last exec request.
	lastExec []byte

	destroyed []string
	missing   map[string]bool
	noTool    bool

	// toolStatus/toolBody let a test serve a specific tool failure.
	toolStatus int
	toolBody   any
}

func (f *fakeNode) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/{projectId}/environments", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.lastProvision = readAll(f.t, r)
		f.writeJSON(w, f.provisionStatus, f.provisionBody)
	})
	mux.HandleFunc("GET /v1/projects/{projectId}/environments", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		if f.missing[r.PathValue("projectId")] {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		f.writeJSON(w, http.StatusOK, f.provisionBody)
	})
	mux.HandleFunc("DELETE /v1/projects/{projectId}/environments", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		id := r.PathValue("projectId")
		if f.missing[id] {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		f.destroyed = append(f.destroyed, id)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/projects/{projectId}/ttl", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		_ = readAll(f.t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/projects/{projectId}/environments/{name}/exec", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.lastExec = readAll(f.t, r)
		f.writeJSON(w, http.StatusOK, f.execBody)
	})
	mux.HandleFunc("POST /v1/projects/{projectId}/environments/{name}/tools/{tool}", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		if f.toolStatus != 0 {
			f.writeJSON(w, f.toolStatus, f.toolBody)
			return
		}
		if f.noTool {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"error": "tool not found"})
			return
		}
		f.writeJSON(w, http.StatusOK, ecosystem.ToolResult{OK: true, Content: "done"})
	})
	return mux
}

func (f *fakeNode) writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func readAll(t *testing.T, r *http.Request) []byte {
	t.Helper()
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return raw
}

// newFake stands a node up and returns a driver pointed at it.
func newFake(t *testing.T, node *fakeNode) (*Driver, *httptest.Server) {
	t.Helper()
	node.t = t
	if node.provisionStatus == 0 {
		node.provisionStatus = http.StatusAccepted
	}
	srv := httptest.NewServer(node.mux())
	t.Cleanup(srv.Close)
	remote, err := New(srv.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return remote, srv
}

func runningEcosystem() ecosystem.WireEcosystem {
	return ecosystem.WireEcosystem{
		ID:        "job-8f21",
		Namespace: "job-8f21.naoki.local",
		Status:    ecosystem.WireStatusRunning,
		Units: []ecosystem.WireUnit{{
			Name:           "agent",
			Host:           "10.88.0.4",
			Ports:          []int{8080, 9090},
			ContainerPorts: []int{8080, 9090},
			PublishedHost:  "nknode-03.example.internal",
			PublishedPorts: []int{34011, 34012},
			Endpoint:       "nknode-03.example.internal:34011",
			Status:         ecosystem.WireStatusRunning,
		}},
	}
}

func goodSpec() ecosystem.Spec {
	return ecosystem.Spec{
		Name: "job-8f21",
		TTL:  90 * time.Minute,
		Units: []ecosystem.Unit{{
			Name:   "agent",
			Image:  "ghcr.io/rosvelthq/naoki-agent:1.4.2",
			Net:    ecosystem.NetBridge,
			Ports:  []ecosystem.Port{{Port: 8080}, {Port: 9090, Protocol: "udp"}},
			Limits: ecosystem.Limits{CPUMillis: 2000, MemoryMiB: 2048},
		}},
	}
}

// TestRemote_ProvisionExecDestroy is the end-to-end the plan asks for: the three
// verbs over real serialization, against a node that answers the way nknode
// answers.
func TestRemote_ProvisionExecDestroy(t *testing.T) {
	node := &fakeNode{
		provisionBody: runningEcosystem(),
		execBody:      ecosystem.WireExecResult{ExitCode: 0, Stdout: "ok\n"},
	}
	remote, _ := newFake(t, node)
	ctx := context.Background()

	got, err := remote.Provision(ctx, goodSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if got.Ref != "job-8f21" {
		t.Errorf("ref = %q, want job-8f21", got.Ref)
	}
	if got.Status != ecosystem.StatusActive {
		t.Errorf("status = %q, want ACTIVE", got.Status)
	}
	unit, ok := got.Unit("agent")
	if !ok {
		t.Fatalf("no unit named agent in %+v", got.Units)
	}
	if unit.Ref != "job-8f21:agent" {
		t.Errorf("unit ref = %q, want job-8f21:agent — the encoding the product already persists", unit.Ref)
	}

	res, err := remote.Exec(ctx, unit.Ref, ecosystem.Command{Argv: []string{"/bin/true"}, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if res.Stdout != "ok\n" {
		t.Errorf("stdout = %q", res.Stdout)
	}
	var sent ecosystem.WireExecRequest
	if err := json.Unmarshal(node.lastExec, &sent); err != nil {
		t.Fatalf("decode what the node received: %v", err)
	}
	if sent.TimeoutSeconds != 30 {
		t.Errorf("timeoutSeconds on the wire = %d, want 30", sent.TimeoutSeconds)
	}

	// The bytes that actually left must be the bytes the fixture froze.
	wantBody, err := os.ReadFile(filepath.Join("..", "testdata", "provision_request.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var wantReq, sentReq ecosystem.WireProvisionRequest
	if err := json.Unmarshal(wantBody, &wantReq); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if err := json.Unmarshal(node.lastProvision, &sentReq); err != nil {
		t.Fatalf("decode what the node received: %v", err)
	}
	if sentReq.TTLMinutes != wantReq.TTLMinutes {
		t.Errorf("ttlMinutes on the wire = %d, want %d", sentReq.TTLMinutes, wantReq.TTLMinutes)
	}
	if len(sentReq.Units) != 1 || sentReq.Units[0].Memory != wantReq.Units[0].Memory {
		t.Errorf("units on the wire = %+v", sentReq.Units)
	}

	if err := remote.Destroy(ctx, got.Ref); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	if len(node.destroyed) != 1 || node.destroyed[0] != "job-8f21" {
		t.Errorf("destroyed = %v", node.destroyed)
	}
}

func TestRemote_RenewSendsTTL(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody []byte
	driver, err := New("http://node.test")
	if err != nil {
		t.Fatal(err)
	}
	driver.client = transport.New(doerFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod, gotPath = req.Method, req.URL.EscapedPath()
		gotBody, err = io.ReadAll(req.Body)
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, err
	}))
	if err := driver.Renew(context.Background(), "job-8f21", 75*time.Minute); err != nil {
		t.Fatal(err)
	}
	var sent ecosystem.WireRenewRequest
	if err := json.Unmarshal(gotBody, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.TTLMinutes != 75 {
		t.Fatalf("ttlMinutes = %d, want 75", sent.TTLMinutes)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/projects/job-8f21/ttl" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
}

// TestRemote_UnsupportedSurvivesTheWire is the plan's real requirement: a code
// has to mean the same thing on the far side of serialization.
//
// This is the test the mandatory mutation targets. Making statusError discard
// the body's code must fail it.
func TestRemote_UnsupportedSurvivesTheWire(t *testing.T) {
	node := &fakeNode{
		provisionStatus: http.StatusBadRequest,
		provisionBody:   ecosystem.WireError{Code: ecosystem.CodeUnsupported, Message: "this node has no gpu units"},
	}
	remote, _ := newFake(t, node)

	_, err := remote.Provision(context.Background(), goodSpec())
	if err == nil {
		t.Fatal("want an error")
	}
	if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("code did not survive the wire: got %q, want UNSUPPORTED (err: %v)", ecosystem.CodeOf(err), err)
	}
	if got := err.Error(); got == "" {
		t.Error("error message is empty")
	}
}

// TestRemote_FailedProvisionArrivesWith202 pins the trap in this protocol: the
// status line says the request was accepted and the body says it failed. A
// driver that trusts the status line reports a broken ecosystem as a healthy
// one.
func TestRemote_FailedProvisionArrivesWith202(t *testing.T) {
	failed := ecosystem.WireEcosystem{
		ID:        "job-8f21",
		Namespace: "job-8f21.naoki.local",
		Status:    ecosystem.WireStatusFailed,
		Error:     "no capacity for 2 vcpu on this node",
		Code:      ecosystem.CodeExhausted,
	}
	node := &fakeNode{provisionStatus: http.StatusAccepted, provisionBody: failed}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err == nil {
		t.Fatal("a 202 whose body says failed is a failure")
	}
	if !ecosystem.IsCode(err, ecosystem.CodeExhausted) {
		t.Errorf("code = %q, want EXHAUSTED", ecosystem.CodeOf(err))
	}
	// The contract requires the ref back on a failure, so the caller can
	// reconcile instead of leaking an ecosystem it cannot name.
	if got.Ref != "job-8f21" {
		t.Errorf("ref on failure = %q, want job-8f21", got.Ref)
	}
}

// TestRemote_FailedUnitFailsTheWholeCall keeps the contract's promise that a
// successful Provision never hands back a broken unit.
func TestRemote_FailedUnitFailsTheWholeCall(t *testing.T) {
	body := runningEcosystem()
	body.Units[0].Status = ecosystem.WireStatusFailed
	body.Units[0].Error = "kernel did not boot"
	body.Units[0].Code = ecosystem.CodeInternal
	node := &fakeNode{provisionBody: body}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err == nil {
		t.Fatal("a failed unit must fail the call")
	}
	if len(got.Units) != 0 {
		t.Errorf("a failed call must not report units: %+v", got.Units)
	}
}

func TestRemote_DestroyIsIdempotent(t *testing.T) {
	node := &fakeNode{missing: map[string]bool{"gone": true}}
	remote, _ := newFake(t, node)

	if err := remote.Destroy(context.Background(), "gone"); err != nil {
		t.Fatalf("destroying what is already gone must return nil, got %v", err)
	}
}

func TestRemote_InspectMissingIsNotFound(t *testing.T) {
	node := &fakeNode{missing: map[string]bool{"gone": true}, provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	_, err := remote.Inspect(context.Background(), "gone")
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("code = %q, want NOT_FOUND (err: %v)", ecosystem.CodeOf(err), err)
	}
}

// TestRemote_ToolMissingIsUnsupported keeps the mapping the port already has:
// a tool the unit does not implement is ErrToolUnsupported, not a 404.
func TestRemote_ToolMissingIsUnsupported(t *testing.T) {
	node := &fakeNode{noTool: true}
	remote, _ := newFake(t, node)

	_, err := remote.RunTool(context.Background(), "job-8f21:agent", "review", nil)
	if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("code = %q, want UNSUPPORTED (err: %v)", ecosystem.CodeOf(err), err)
	}
}

// TestRemote_ToolCodeSeparatesMissingToolFromMissingEcosystem pins the fix for a
// real collapse: on this protocol one status (404) answers "no such tool", "no
// such unit" and "no such ecosystem". The old client read all three as
// ErrToolUnsupported, so a destroyed ecosystem looked like a missing feature and
// a caller would degrade instead of reconciling.
func TestRemote_ToolCodeSeparatesMissingToolFromMissingEcosystem(t *testing.T) {
	cases := []struct {
		name string
		body any
		want ecosystem.Code
	}{
		{"the node says the tool is unsupported", ecosystem.WireError{Code: ecosystem.CodeUnsupported, Message: "tool not found"}, ecosystem.CodeUnsupported},
		{"the node says the ecosystem is gone", ecosystem.WireError{Code: ecosystem.CodeNotFound, Message: "project not found"}, ecosystem.CodeNotFound},
		// A node that predates the field gives nothing to tell them apart, so
		// the old collapse is the only answer left.
		{"an older node sends no code", map[string]string{"error": "tool not found"}, ecosystem.CodeUnsupported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &fakeNode{toolStatus: http.StatusNotFound, toolBody: tc.body}
			remote, _ := newFake(t, node)

			_, err := remote.RunTool(context.Background(), "job-8f21:agent", "review", nil)
			if !ecosystem.IsCode(err, tc.want) {
				t.Fatalf("code = %q, want %q (err: %v)", ecosystem.CodeOf(err), tc.want, err)
			}
		})
	}
}

func TestRemote_RunToolReturnsTheResult(t *testing.T) {
	node := &fakeNode{}
	remote, _ := newFake(t, node)

	got, err := remote.RunTool(context.Background(), "job-8f21:agent", "review", []byte(`{"path":"x"}`))
	if err != nil {
		t.Fatalf("RunTool: %v", err)
	}
	if !got.OK || got.Content != "done" {
		t.Errorf("got %+v", got)
	}
}

// TestRemote_RefusesWhatItCannotSay is the whole point of the Declaration: every
// field this protocol has no room for is refused with a code, before anything
// reaches the wire. Silently dropping any of these is the failure mode this
// package exists to remove.
func TestRemote_RefusesWhatItCannotSay(t *testing.T) {
	cases := []struct {
		name string
		want ecosystem.Code
		edit func(*ecosystem.Spec)
	}{
		{"no name", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Name = "" }},
		{"no units", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units = nil }},
		{"duplicate unit names", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units = append(s.Units, s.Units[0]) }},
		{"no image", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Image = "" }},
		{"undefined net mode", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Net = "vpn" }},
		{"unset net mode", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Net = "" }},
		// Fractional CPU is UNSUPPORTED, not INVALID: docker serves it exactly,
		// so the caller learns another driver would.
		{"one and a half CPUs", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Units[0].Limits.CPUMillis = 1500 }},
		{"half a CPU", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Units[0].Limits.CPUMillis = 500 }},
		// Sub-MiB memory cannot be written down any more, which is the point of
		// the unit being in the name. What is still expressible is nonsense:
		{"negative memory", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Limits.MemoryMiB = -1 }},
		{"negative disk", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Limits.DiskMiB = -1 }},
		{"negative cpu", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Limits.CPUMillis = -1 }},
		{"ttl that is not whole minutes", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.TTL = 90 * time.Second }},
		{"port zero", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Ports = []ecosystem.Port{{Port: 0}} }},
		{"mount with no path", ecosystem.CodeInvalid, func(s *ecosystem.Spec) { s.Units[0].Mounts = []ecosystem.Mount{{Path: ""}} }},

		{"host network", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Units[0].Net = ecosystem.NetHost }},
		{"no network", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Units[0].Net = ecosystem.NetNone }},
		{"dns aliases", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Units[0].Aliases = []string{"db"} }},
		{"host mount", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) {
			s.Units[0].Mounts = []ecosystem.Mount{{HostPath: "/srv/cache", Path: "/opt/cache"}}
		}},
		{"chosen published port", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) {
			s.Units[0].Ports = []ecosystem.Port{{Port: 8080, PublishedPort: 34011}}
		}},
		{"labels", ecosystem.CodeUnsupported, func(s *ecosystem.Spec) { s.Labels = map[string]string{"naoki.phase": "boot"} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &fakeNode{provisionBody: runningEcosystem()}
			remote, _ := newFake(t, node)
			spec := goodSpec()
			tc.edit(&spec)

			_, err := remote.Provision(context.Background(), spec)
			if !ecosystem.IsCode(err, tc.want) {
				t.Fatalf("code = %q, want %q (err: %v)", ecosystem.CodeOf(err), tc.want, err)
			}
			if node.calls != 0 {
				t.Errorf("a refusal reached the wire: %d call(s)", node.calls)
			}
		})
	}
}

// TestRemote_AcceptsWhatItDeclares is the other half: every capability the
// driver does declare must actually go through.
func TestRemote_AcceptsWhatItDeclares(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	spec := goodSpec()
	spec.Units[0].Limits.DiskMiB = 20480    // ecosystem.CapDiskLimit
	spec.TTL = 90 * time.Minute             // ecosystem.CapTTL
	spec.Units[0].Net = ecosystem.NetBridge // ecosystem.CapBridgeNet

	if _, err := remote.Provision(context.Background(), spec); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if node.calls != 1 {
		t.Fatalf("calls = %d, want 1", node.calls)
	}
}

// TestRemote_AddressPairsPublishedPorts pins the index pairing, which is the
// only thing that says which outside port belongs to which inside port.
func TestRemote_AddressPairsPublishedPorts(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	unit, _ := got.Unit("agent")
	want := ecosystem.Address{
		Host:          "10.88.0.4",
		PublishedHost: "nknode-03.example.internal",
		Endpoint:      "nknode-03.example.internal:34011",
		Ports: []ecosystem.PortBinding{
			{UnitPort: 8080, PublishedPort: 34011, Protocol: "tcp"},
			{UnitPort: 9090, PublishedPort: 34012, Protocol: "tcp"},
		},
	}
	if !reflect.DeepEqual(unit.Address, want) {
		t.Errorf("address\n got %+v\nwant %+v", unit.Address, want)
	}
}

// TestRemote_AddressFallsBackToTheOlderPortsField keeps a node that predates
// containerPorts readable.
func TestRemote_AddressFallsBackToTheOlderPortsField(t *testing.T) {
	body := runningEcosystem()
	body.Units[0].ContainerPorts = nil
	node := &fakeNode{provisionBody: body}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	unit, _ := got.Unit("agent")
	if len(unit.Address.Ports) != 2 || unit.Address.Ports[0].UnitPort != 8080 {
		t.Errorf("ports = %+v", unit.Address.Ports)
	}
}

// TestRemote_InventsNoPublishedHost: when the node names no outside host there
// is none. Today's adapter guesses 127.0.0.1, which is only right when the node
// shares a machine with its caller — that guess is the caller's policy and must
// not be baked into the contract.
func TestRemote_InventsNoPublishedHost(t *testing.T) {
	body := runningEcosystem()
	body.Units[0].PublishedHost = ""
	node := &fakeNode{provisionBody: body}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	unit, _ := got.Unit("agent")
	if unit.Address.PublishedHost != "" {
		t.Errorf("published host = %q, want empty", unit.Address.PublishedHost)
	}
}

// TestRemote_TransportFailureIsUnavailable: nothing is known about whether the
// request landed, which is what UNAVAILABLE means — and the contract requires
// the ref back so the caller can reconcile.
func TestRemote_TransportFailureIsUnavailable(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	node.t = t
	srv := httptest.NewServer(node.mux())
	remote, err := New(srv.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv.Close()

	got, err := remote.Provision(context.Background(), goodSpec())
	if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE (err: %v)", ecosystem.CodeOf(err), err)
	}
	if got.Ref != "job-8f21" {
		t.Errorf("ref = %q, want job-8f21: an indeterminate outcome must still be reconcilable", got.Ref)
	}
}

// TestRemote_CancelledContextStaysRecognizable: wrapping must not hide the
// context error from errors.Is, or every retry loop upstream misclassifies it.
func TestRemote_CancelledContextStaysRecognizable(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := remote.Provision(ctx, goodSpec())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("errors.Is(err, context.Canceled) = false, err = %v", err)
	}
	if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
		t.Errorf("code = %q, want UNAVAILABLE", ecosystem.CodeOf(err))
	}
}

// TestRemote_UnknownCodeOnTheWireIsInternal: a node ahead of this build, or a
// typo, must never read as a code a caller branches on.
func TestRemote_UnknownCodeOnTheWireIsInternal(t *testing.T) {
	node := &fakeNode{
		provisionStatus: http.StatusBadRequest,
		provisionBody:   map[string]string{"code": "TEAPOT", "error": "short and stout"},
	}
	remote, _ := newFake(t, node)

	_, err := remote.Provision(context.Background(), goodSpec())
	if !ecosystem.IsCode(err, ecosystem.CodeInternal) {
		t.Fatalf("code = %q, want INTERNAL", ecosystem.CodeOf(err))
	}
}

// TestRemote_UncodedErrorFallsBackToTheStatus keeps a node that predates the
// code field usable: the status line is the fallback, never the primary.
func TestRemote_UncodedErrorFallsBackToTheStatus(t *testing.T) {
	node := &fakeNode{
		provisionStatus: http.StatusServiceUnavailable,
		provisionBody:   map[string]string{"error": "no free slot"},
	}
	remote, _ := newFake(t, node)

	_, err := remote.Provision(context.Background(), goodSpec())
	if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE", ecosystem.CodeOf(err))
	}
	if got := err.Error(); !strings.Contains(got, "no free slot") {
		t.Errorf("message lost the node's reason: %q", got)
	}
}

// TestRemote_ExecErrorCarriesItsCode: the exec body is a 200 with an error
// field, the same shape trap as provision.
func TestRemote_ExecErrorCarriesItsCode(t *testing.T) {
	node := &fakeNode{execBody: ecosystem.WireExecResult{Error: "nkpod did not answer", Code: ecosystem.CodeUnavailable}}
	remote, _ := newFake(t, node)

	_, err := remote.Exec(context.Background(), "job-8f21:agent", ecosystem.Command{Argv: []string{"/bin/true"}})
	if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE (err: %v)", ecosystem.CodeOf(err), err)
	}
}

// TestRemote_NonZeroExitIsAResult, not an error.
func TestRemote_NonZeroExitIsAResult(t *testing.T) {
	node := &fakeNode{execBody: ecosystem.WireExecResult{ExitCode: 7, Stderr: "boom"}}
	remote, _ := newFake(t, node)

	res, err := remote.Exec(context.Background(), "job-8f21:agent", ecosystem.Command{Argv: []string{"/bin/false"}})
	if err != nil {
		t.Fatalf("a non-zero exit is a result, not an error: %v", err)
	}
	if res.ExitCode != 7 {
		t.Errorf("exit = %d, want 7", res.ExitCode)
	}
}

func TestRemote_ExecRejectsAnUnaddressableRef(t *testing.T) {
	node := &fakeNode{}
	remote, _ := newFake(t, node)

	_, err := remote.Exec(context.Background(), "job-8f21", ecosystem.Command{Argv: []string{"/bin/true"}})
	if !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
		t.Fatalf("code = %q, want INVALID", ecosystem.CodeOf(err))
	}
	if node.calls != 0 {
		t.Errorf("an unaddressable ref reached the wire")
	}
}

// TestExecSeconds covers the one place rounding is allowed, and the one place
// it is not.
func TestExecSeconds(t *testing.T) {
	t.Run("a stated timeout rounds up and is never capped", func(t *testing.T) {
		got, err := execSeconds(context.Background(), "Exec", 1500*time.Millisecond)
		if err != nil || got != 2 {
			t.Fatalf("got %d, %v; want 2, nil", got, err)
		}
		got, err = execSeconds(context.Background(), "Exec", 2*time.Hour)
		if err != nil || got != 7200 {
			t.Fatalf("a stated timeout must not be shortened: got %d, %v", got, err)
		}
	})
	t.Run("a derived timeout is capped", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		got, err := execSeconds(ctx, "Exec", 0)
		if err != nil || got != remoteDerivedExecCap {
			t.Fatalf("got %d, %v; want %d, nil", got, err, remoteDerivedExecCap)
		}
	})
	t.Run("no bound at all is the protocol default", func(t *testing.T) {
		got, err := execSeconds(context.Background(), "Exec", 0)
		if err != nil || got != remoteDefaultExecSeconds {
			t.Fatalf("got %d, %v", got, err)
		}
	})
	t.Run("an expired deadline is unavailable", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		if _, err := execSeconds(ctx, "Exec", 0); !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("code = %q, want UNAVAILABLE", ecosystem.CodeOf(err))
		}
	})
}

// TestRemote_ProvisionRequestMatchesTheFixture ties the driver to the frozen
// bytes: the request it builds must be the request in testdata/, or the fixture
// is freezing something nothing sends.
//
// It reads provision_request_remote.json and not provision_request.json, and the
// difference between the two is the whole point. The protocol fixture carries
// every field WireUnitSpec has, command and workingDir included, because that is
// the shape a node parses. This driver's bytes do not carry those two, because
// nknode reads neither and sending them would be a silent drop — so the driver
// refuses them (CapBootCommand) instead, and its golden says so.
func TestRemote_ProvisionRequestMatchesTheFixture(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)
	spec := ecosystem.Spec{
		Name: "job-8f21",
		TTL:  90 * time.Minute,
		Units: []ecosystem.Unit{{
			Name:  "agent",
			Image: "ghcr.io/rosvelthq/naoki-agent:1.4.2",
			Net:   ecosystem.NetBridge,
			Ports: []ecosystem.Port{{Port: 8080}, {Port: 9090, Protocol: "udp"}},
			Env:   map[string]string{"NAOKI_ROLE": "agent", "NAOKI_TICKET": "tkt_01JQ8"},
			Mounts: []ecosystem.Mount{
				{Path: "/workspace", Ephemeral: true},
				{Path: "/opt/cache", ReadOnly: true},
			},
			Limits: ecosystem.Limits{CPUMillis: 2000, MemoryMiB: 2048, DiskMiB: 20480},
		}},
	}

	if _, err := remote.Provision(context.Background(), spec); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	want, err := os.ReadFile(filepath.Join("..", "testdata", "provision_request_remote.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var built bytes.Buffer
	if err := json.Indent(&built, node.lastProvision, "", "  "); err != nil {
		t.Fatalf("format request: %v", err)
	}
	if built.String()+"\n" != string(want) {
		t.Errorf("the driver does not build the frozen request.\n--- fixture\n%s\n--- built\n%s", want, built.String())
	}
}

// TestRemote_RefusesABootCommandItCannotDeliver: WireUnitSpec has command and
// workingDir, and nknode's boot path reads neither — it touches env.Name,
// env.Image, env.Ports, env.CPU, env.Memory, env.Env, env.Mounts and
// env.RootfsSizeMB, and stops there. A driver that put those two fields on the
// wire anyway would report success while the unit ran its image's entrypoint,
// which is the failure this contract exists to remove.
//
// A real caller asks for it today: boot_config.go in
// core/application/library/environments sets Command to a keep-alive shell on
// every environment it boots. Docker runs it, this protocol drops it, and until
// now said nothing. What that costs downstream is not claimed here.
func TestRemote_RefusesABootCommandItCannotDeliver(t *testing.T) {
	for _, tt := range []struct {
		name string
		unit func(*ecosystem.Unit)
	}{
		{"command", func(u *ecosystem.Unit) { u.Command = []string{"/bin/sh", "-c", "sleep 1"} }},
		{"working dir", func(u *ecosystem.Unit) { u.WorkingDir = "/workspace" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			node := &fakeNode{provisionBody: runningEcosystem()}
			remote, _ := newFake(t, node)
			spec := goodSpec()
			tt.unit(&spec.Units[0])

			_, err := remote.Provision(context.Background(), spec)
			if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
				t.Fatalf("Provision = %v, want UNSUPPORTED", err)
			}
			if node.lastProvision != nil {
				t.Errorf("the request reached the node anyway: %s", node.lastProvision)
			}
		})
	}
}

// TestRemote_RefusesPerUnitLabels: the wire has no label field at all, so a
// per-unit label is as undeliverable as an ecosystem-wide one. A driver that gates
// Spec.Labels and forgets Unit.Labels has a silent drop nobody would look for,
// which is exactly how the boot command got lost for years.
func TestRemote_RefusesPerUnitLabels(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)
	spec := goodSpec()
	spec.Units[0].Labels = map[string]string{"naoki.service": "agent"}

	_, err := remote.Provision(context.Background(), spec)
	if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("Provision = %v, want UNSUPPORTED", err)
	}
	if node.lastProvision != nil {
		t.Errorf("the request reached the node anyway: %s", node.lastProvision)
	}
}

func TestNew_RejectsAUselessURL(t *testing.T) {
	for _, bad := range []string{"", "   ", "nknode.internal", "ftp://nknode", "http://"} {
		if _, err := New(bad); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
			t.Errorf("New(%q) = %v, want INVALID", bad, err)
		}
	}
}

// TestRemote_DeclaresItself so a conformance failure in step 03 can name the
// driver that failed.
func TestRemote_DeclaresItself(t *testing.T) {
	remote, err := New("http://nknode.invalid")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	d := remote.Declaration()
	if d.Driver != "remote" {
		t.Errorf("driver = %q", d.Driver)
	}
	for _, c := range []ecosystem.Capability{ecosystem.CapTTL, ecosystem.CapBridgeNet, ecosystem.CapPublishedPorts, ecosystem.CapDiskLimit, ecosystem.CapTools, ecosystem.CapTerminal} {
		if !d.Supports(c) {
			t.Errorf("does not declare %q", c)
		}
	}
	for _, c := range []ecosystem.Capability{
		ecosystem.CapNoNet, ecosystem.CapHostNet, ecosystem.CapAliases, ecosystem.CapHostMounts, ecosystem.CapFixedPublishedPorts,
		ecosystem.CapLabels, ecosystem.CapMaintenance, ecosystem.CapCopyPath, ecosystem.CapIncarnationRefs, ecosystem.CapFractionalCPU,
		ecosystem.CapBootCommand,
	} {
		if d.Supports(c) {
			t.Errorf("declares %q, which this protocol cannot honour", c)
		}
	}
}

// --- DialAddress -------------------------------------------------------------

func TestRemote_DialAddressPrefersThePublishedSide(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	got, err := remote.DialAddress(context.Background(), unitRef("job-8f21", "agent"), 9090)
	if err != nil {
		t.Fatal(err)
	}
	// 9090 is the second declared port, so its published number is the second in
	// publishedPorts. Pairing by position is the whole protocol here; reading the
	// first would route a caller into another port of the same unit.
	if got != "nknode-03.example.internal:34012" {
		t.Fatalf("addr = %q", got)
	}
}

// TestRemote_DialAddressFallsBackToTheNodesOwnHost is the one place this driver
// deliberately answers something the driver it replaces does not. With no
// publishedHost the legacy adapter substitutes 127.0.0.1, which is right only
// when the node shares a machine with the caller. The node's own base URL is the
// same value in that case and the correct one otherwise.
func TestRemote_DialAddressFallsBackToTheNodesOwnHost(t *testing.T) {
	body := runningEcosystem()
	body.Units[0].PublishedHost = ""
	node := &fakeNode{provisionBody: body}
	remote, srv := newFake(t, node)

	got, err := remote.DialAddress(context.Background(), unitRef("job-8f21", "agent"), 8080)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := net.SplitHostPort(got)
	if err != nil {
		t.Fatalf("addr %q: %v", got, err)
	}
	wantHost, _, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if host != wantHost {
		t.Fatalf("host = %q, want the node's own host %q", host, wantHost)
	}
	// And still the published port: the port is republished even when the node
	// does not name the host it republished it on.
	if !strings.HasSuffix(got, ":34011") {
		t.Fatalf("addr = %q, want the published port", got)
	}
}

// TestRemote_DialAddressUsesTheUnitsOwnPortWhenNothingIsRepublished: a node that
// publishes nothing still answers inside its own network, and that is where a
// caller on the same network has to dial.
func TestRemote_DialAddressUsesTheUnitsOwnPortWhenNothingIsRepublished(t *testing.T) {
	body := runningEcosystem()
	body.Units[0].PublishedPorts = nil
	body.Units[0].PublishedHost = ""
	node := &fakeNode{provisionBody: body}
	remote, _ := newFake(t, node)

	got, err := remote.DialAddress(context.Background(), unitRef("job-8f21", "agent"), 8080)
	if err != nil {
		t.Fatal(err)
	}
	if got != "10.88.0.4:8080" {
		t.Fatalf("addr = %q", got)
	}
}

func TestRemote_DialAddressSaysNotFoundRatherThanGuessing(t *testing.T) {
	cases := []struct {
		name string
		ref  ecosystem.UnitRef
		port uint16
		body func(ecosystem.WireEcosystem) ecosystem.WireEcosystem
		code ecosystem.Code
	}{
		{
			name: "a unit the node does not report",
			ref:  unitRef("job-8f21", "sidecar"),
			port: 8080,
			code: ecosystem.CodeNotFound,
		},
		{
			name: "a port the unit does not declare",
			ref:  unitRef("job-8f21", "agent"),
			port: 7000,
			code: ecosystem.CodeNotFound,
		},
		{
			name: "a unit with no host at all",
			ref:  unitRef("job-8f21", "agent"),
			port: 8080,
			body: func(w ecosystem.WireEcosystem) ecosystem.WireEcosystem {
				w.Units[0].Host = ""
				w.Units[0].PublishedHost = ""
				w.Units[0].PublishedPorts = nil
				w.Units[0].Endpoint = ""
				return w
			},
			code: ecosystem.CodeNotFound,
		},
		{
			name: "a ref this driver cannot address",
			ref:  "job-8f21",
			port: 8080,
			code: ecosystem.CodeInvalid,
		},
		{
			name: "no port",
			ref:  unitRef("job-8f21", "agent"),
			port: 0,
			code: ecosystem.CodeInvalid,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := runningEcosystem()
			if tc.body != nil {
				body = tc.body(body)
			}
			node := &fakeNode{provisionBody: body}
			remote, _ := newFake(t, node)

			got, err := remote.DialAddress(context.Background(), tc.ref, tc.port)
			if err == nil {
				t.Fatalf("addr = %q, want a refusal", got)
			}
			if ecosystem.CodeOf(err) != tc.code {
				t.Fatalf("code = %q, want %q (%v)", ecosystem.CodeOf(err), tc.code, err)
			}
			if got != "" {
				t.Fatalf("a refusal must carry no address, got %q", got)
			}
		})
	}
}

// TestRemote_DialAddressRefusalsCostNoRoundTrip: a ref this driver cannot even
// parse must not become a GET against the node.
func TestRemote_DialAddressRefusalsCostNoRoundTrip(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem()}
	remote, _ := newFake(t, node)

	if _, err := remote.DialAddress(context.Background(), "job-8f21", 8080); err == nil {
		t.Fatal("expected a refusal")
	}
	if _, err := remote.DialAddress(context.Background(), unitRef("job-8f21", "agent"), 0); err == nil {
		t.Fatal("expected a refusal")
	}
	if node.calls != 0 {
		t.Fatalf("calls = %d, want none", node.calls)
	}
}

func TestRemote_DialAddressOnAMissingEcosystemIsNotFound(t *testing.T) {
	node := &fakeNode{provisionBody: runningEcosystem(), missing: map[string]bool{"gone": true}}
	remote, _ := newFake(t, node)

	_, err := remote.DialAddress(context.Background(), unitRef("gone", "agent"), 8080)
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("err = %v, want NOT_FOUND", err)
	}
}

// --- Exists ------------------------------------------------------------------

func TestRemote_ExistsSeparatesGoneFromUnreachable(t *testing.T) {
	t.Run("a project the node has is true", func(t *testing.T) {
		node := &fakeNode{provisionBody: runningEcosystem()}
		remote, _ := newFake(t, node)

		got, err := remote.Exists(context.Background(), "job-8f21")
		if err != nil || !got {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("a 404 is false and not an error", func(t *testing.T) {
		// This is the answer the reconciler acts on. An error here would stop every
		// sweep, and a row whose ecosystem is gone would hold its ticket's slot
		// forever.
		node := &fakeNode{provisionBody: runningEcosystem(), missing: map[string]bool{"gone": true}}
		remote, _ := newFake(t, node)

		got, err := remote.Exists(context.Background(), "gone")
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if got {
			t.Fatal("got true for a project the node does not have")
		}
	})

	t.Run("an unreachable node is an error and never false", func(t *testing.T) {
		// Nothing is known, and false would mean "tear it down".
		remote, srv := newFake(t, &fakeNode{provisionBody: runningEcosystem()})
		srv.Close()

		got, err := remote.Exists(context.Background(), "job-8f21")
		if err == nil {
			t.Fatal("expected an error")
		}
		if got {
			t.Fatal("got true from a node that cannot be reached")
		}
		if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("code = %s, want UNAVAILABLE (%v)", ecosystem.CodeOf(err), err)
		}
	})

	t.Run("no ref costs no round trip", func(t *testing.T) {
		node := &fakeNode{provisionBody: runningEcosystem()}
		remote, _ := newFake(t, node)

		if _, err := remote.Exists(context.Background(), "  "); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
			t.Fatalf("err = %v, want INVALID", err)
		}
		if node.calls != 0 {
			t.Fatalf("calls = %d, want none", node.calls)
		}
	})
}

// A node asked to pull a bare sha256 digest has nowhere to pull it from, and the
// image builder does hand those out — the ECS stub publishes a digest with no
// registry in front of it. The legacy driver on this substrate qualifies them,
// so this driver has to qualify them identically or image pulls break the day it
// takes over.
func TestPullRef(t *testing.T) {
	const digest = "sha256:abc123"
	cases := []struct {
		name       string
		host, repo string
		in, want   string
	}{
		{"bare digest is qualified", "reg:5000", "naoki/dev", digest, "reg:5000/naoki/dev@" + digest},
		{"repository slashes are trimmed", "reg:5000", "/naoki/dev/", digest, "reg:5000/naoki/dev@" + digest},
		{"a tag is left alone", "reg:5000", "naoki/dev", "naoki-boot:spike", "naoki-boot:spike"},
		{"an already qualified digest is left alone", "reg:5000", "naoki/dev", "other:5000/x@" + digest, "other:5000/x@" + digest},
		{"no host configured leaves it alone", "", "naoki/dev", digest, digest},
		{"no repository configured leaves it alone", "reg:5000", "", digest, digest},
		{"empty ref stays empty", "reg:5000", "naoki/dev", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := New("http://127.0.0.1:1", WithPullRefBase(tc.host, tc.repo))
			if err != nil {
				t.Fatal(err)
			}
			if got := d.pullRef(tc.in); got != tc.want {
				t.Fatalf("pullRef(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// Maintains is present so the host can hand this driver out as the whole
// service, and every method refuses because CapMaintenance is not declared.
func TestMaintainsRefusesWithoutTheCapability(t *testing.T) {
	d, err := New("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := d.List(ctx, nil); !isUnsupported(err) {
		t.Fatalf("List err = %v, want CodeUnsupported", err)
	}
	if err := d.Remove(ctx, ecosystem.UnitRef("e/u")); !isUnsupported(err) {
		t.Fatalf("Remove err = %v, want CodeUnsupported", err)
	}
	if err := d.PruneOrphanNets(ctx); !isUnsupported(err) {
		t.Fatalf("PruneOrphanNets err = %v, want CodeUnsupported", err)
	}
}

func isUnsupported(err error) bool {
	var e *ecosystem.Error
	return errors.As(err, &e) && e.Code == ecosystem.CodeUnsupported
}

// The legacy driver on this substrate sent one configured TTL for every ecosystem
// and ignored Spec.TTL. Keeping that number is deliberate — honouring the Spec
// would take the product's 24h to a node whose dnsmasq leak retains a /24 per
// project for as long as the ecosystem lives.
//
// What is NOT kept is the silent part. With a fixed TTL the driver does not
// declare CapTTL, and the contract says an undeclared capability is refused, not
// dropped. So a spec that states a TTL is answered UNSUPPORTED, and a spec that
// states none gets the configured number.
func TestWithTTLMinutes(t *testing.T) {
	var got ecosystem.WireProvisionRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(ecosystem.WireEcosystem{ID: "e", Status: "running"})
	}))
	defer srv.Close()

	spec := func(ttl time.Duration) ecosystem.Spec {
		return ecosystem.Spec{
			Name:  "e",
			TTL:   ttl,
			Units: []ecosystem.Unit{{Name: "u", Image: "img", Net: ecosystem.NetBridge}},
		}
	}

	fixed, err := New(srv.URL, WithTTLMinutes(120))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixed.Provision(context.Background(), spec(24*time.Hour)); !isUnsupported(err) {
		t.Fatalf("a stated TTL with a fixed one configured: err = %v, want UNSUPPORTED", err)
	}
	if _, err := fixed.Provision(context.Background(), spec(0)); err != nil {
		t.Fatal(err)
	}
	if got.TTLMinutes != 120 {
		t.Fatalf("TTLMinutes = %d, want the configured 120", got.TTLMinutes)
	}

	// Without the option the driver honours the Spec, and says so.
	free, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := free.Provision(context.Background(), spec(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got.TTLMinutes != 1440 {
		t.Fatalf("TTLMinutes = %d, want the Spec's 1440", got.TTLMinutes)
	}
}

// A declaration that claims a capability the driver does not honour is the exact
// failure this contract exists to remove. With a fixed TTL configured, Spec.TTL is
// replaced, so CapTTL must not be claimed — and the conformance suite would not
// notice, because its CapTTL probe checks that a spec carrying a TTL is accepted,
// not that the number survives the trip.
func TestDeclarationDropsCapTTLWhenTheTTLIsFixed(t *testing.T) {
	fixed, err := New("http://127.0.0.1:1", WithTTLMinutes(120))
	if err != nil {
		t.Fatal(err)
	}
	if fixed.Declaration().Supports(ecosystem.CapTTL) {
		t.Fatal("declares CapTTL while replacing the caller's Spec.TTL")
	}
	// Everything else it honours is still declared.
	for _, c := range []ecosystem.Capability{
		ecosystem.CapBridgeNet, ecosystem.CapPublishedPorts, ecosystem.CapDiskLimit,
		ecosystem.CapTools, ecosystem.CapTerminal, ecosystem.CapDialAddress, ecosystem.CapExistenceCheck,
	} {
		if !fixed.Declaration().Supports(c) {
			t.Fatalf("dropped %q along with CapTTL", c)
		}
	}

	free, err := New("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if !free.Declaration().Supports(ecosystem.CapTTL) {
		t.Fatal("without a fixed TTL the driver does honour Spec.TTL and must say so")
	}
}
