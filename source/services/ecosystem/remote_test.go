package ecosystem

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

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
		f.writeJSON(w, http.StatusOK, ToolResult{OK: true, Content: "done"})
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
func newFake(t *testing.T, node *fakeNode) (*Remote, *httptest.Server) {
	t.Helper()
	node.t = t
	if node.provisionStatus == 0 {
		node.provisionStatus = http.StatusAccepted
	}
	srv := httptest.NewServer(node.mux())
	t.Cleanup(srv.Close)
	remote, err := NewRemote(srv.URL)
	if err != nil {
		t.Fatalf("NewRemote: %v", err)
	}
	return remote, srv
}

func runningEcosystem() WireEcosystem {
	return WireEcosystem{
		ID:        "job-8f21",
		Namespace: "job-8f21.naoki.local",
		Status:    WireStatusRunning,
		Units: []WireUnit{{
			Name:           "agent",
			Host:           "10.88.0.4",
			Ports:          []int{8080, 9090},
			ContainerPorts: []int{8080, 9090},
			PublishedHost:  "nknode-03.example.internal",
			PublishedPorts: []int{34011, 34012},
			Endpoint:       "nknode-03.example.internal:34011",
			Status:         WireStatusRunning,
		}},
	}
}

func goodSpec() Spec {
	return Spec{
		Name: "job-8f21",
		TTL:  90 * time.Minute,
		Units: []Unit{{
			Name:   "agent",
			Image:  "ghcr.io/rosvelthq/naoki-agent:1.4.2",
			Net:    NetBridge,
			Ports:  []Port{{Port: 8080}, {Port: 9090, Protocol: "udp"}},
			Limits: Limits{CPUCores: 2, MemoryBytes: 2 << 30},
		}},
	}
}

// TestRemote_ProvisionExecDestroy is the end-to-end the plan asks for: the three
// verbs over real serialization, against a node that answers the way nknode
// answers.
func TestRemote_ProvisionExecDestroy(t *testing.T) {
	node := &fakeNode{
		provisionBody: runningEcosystem(),
		execBody:      WireExecResult{ExitCode: 0, Stdout: "ok\n"},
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
	if got.Status != StatusActive {
		t.Errorf("status = %q, want ACTIVE", got.Status)
	}
	unit, ok := got.Unit("agent")
	if !ok {
		t.Fatalf("no unit named agent in %+v", got.Units)
	}
	if unit.Ref != "job-8f21:agent" {
		t.Errorf("unit ref = %q, want job-8f21:agent — the encoding the product already persists", unit.Ref)
	}

	res, err := remote.Exec(ctx, unit.Ref, Command{Argv: []string{"/bin/true"}, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if res.Stdout != "ok\n" {
		t.Errorf("stdout = %q", res.Stdout)
	}
	var sent WireExecRequest
	if err := json.Unmarshal(node.lastExec, &sent); err != nil {
		t.Fatalf("decode what the node received: %v", err)
	}
	if sent.TimeoutSeconds != 30 {
		t.Errorf("timeoutSeconds on the wire = %d, want 30", sent.TimeoutSeconds)
	}

	// The bytes that actually left must be the bytes the fixture froze.
	wantBody, err := os.ReadFile(filepath.Join("testdata", "provision_request.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var wantReq, sentReq WireProvisionRequest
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

// TestRemote_UnsupportedSurvivesTheWire is the plan's real requirement: a code
// has to mean the same thing on the far side of serialization.
//
// This is the test the mandatory mutation targets. Making statusError discard
// the body's code must fail it.
func TestRemote_UnsupportedSurvivesTheWire(t *testing.T) {
	node := &fakeNode{
		provisionStatus: http.StatusBadRequest,
		provisionBody:   WireError{Code: CodeUnsupported, Message: "this node has no gpu units"},
	}
	remote, _ := newFake(t, node)

	_, err := remote.Provision(context.Background(), goodSpec())
	if err == nil {
		t.Fatal("want an error")
	}
	if !IsCode(err, CodeUnsupported) {
		t.Fatalf("code did not survive the wire: got %q, want UNSUPPORTED (err: %v)", CodeOf(err), err)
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
	failed := WireEcosystem{
		ID:        "job-8f21",
		Namespace: "job-8f21.naoki.local",
		Status:    WireStatusFailed,
		Error:     "no capacity for 2 vcpu on this node",
		Code:      CodeExhausted,
	}
	node := &fakeNode{provisionStatus: http.StatusAccepted, provisionBody: failed}
	remote, _ := newFake(t, node)

	got, err := remote.Provision(context.Background(), goodSpec())
	if err == nil {
		t.Fatal("a 202 whose body says failed is a failure")
	}
	if !IsCode(err, CodeExhausted) {
		t.Errorf("code = %q, want EXHAUSTED", CodeOf(err))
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
	body.Units[0].Status = WireStatusFailed
	body.Units[0].Error = "kernel did not boot"
	body.Units[0].Code = CodeInternal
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
	if !IsCode(err, CodeNotFound) {
		t.Fatalf("code = %q, want NOT_FOUND (err: %v)", CodeOf(err), err)
	}
}

// TestRemote_ToolMissingIsUnsupported keeps the mapping the port already has:
// a tool the unit does not implement is ErrToolUnsupported, not a 404.
func TestRemote_ToolMissingIsUnsupported(t *testing.T) {
	node := &fakeNode{noTool: true}
	remote, _ := newFake(t, node)

	_, err := remote.RunTool(context.Background(), "job-8f21:agent", "review", nil)
	if !IsCode(err, CodeUnsupported) {
		t.Fatalf("code = %q, want UNSUPPORTED (err: %v)", CodeOf(err), err)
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
		want Code
	}{
		{"the node says the tool is unsupported", WireError{Code: CodeUnsupported, Message: "tool not found"}, CodeUnsupported},
		{"the node says the ecosystem is gone", WireError{Code: CodeNotFound, Message: "project not found"}, CodeNotFound},
		// A node that predates the field gives nothing to tell them apart, so
		// the old collapse is the only answer left.
		{"an older node sends no code", map[string]string{"error": "tool not found"}, CodeUnsupported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &fakeNode{toolStatus: http.StatusNotFound, toolBody: tc.body}
			remote, _ := newFake(t, node)

			_, err := remote.RunTool(context.Background(), "job-8f21:agent", "review", nil)
			if !IsCode(err, tc.want) {
				t.Fatalf("code = %q, want %q (err: %v)", CodeOf(err), tc.want, err)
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
		want Code
		edit func(*Spec)
	}{
		{"no name", CodeInvalid, func(s *Spec) { s.Name = "" }},
		{"no units", CodeInvalid, func(s *Spec) { s.Units = nil }},
		{"duplicate unit names", CodeInvalid, func(s *Spec) { s.Units = append(s.Units, s.Units[0]) }},
		{"no image", CodeInvalid, func(s *Spec) { s.Units[0].Image = "" }},
		{"undefined net mode", CodeInvalid, func(s *Spec) { s.Units[0].Net = "vpn" }},
		{"unset net mode", CodeInvalid, func(s *Spec) { s.Units[0].Net = "" }},
		// Fractional CPU is UNSUPPORTED, not INVALID: docker serves it exactly,
		// so the caller learns another driver would.
		{"fractional cores", CodeUnsupported, func(s *Spec) { s.Units[0].Limits.CPUCores = 1.5 }},
		{"half a core", CodeUnsupported, func(s *Spec) { s.Units[0].Limits.CPUCores = 0.5 }},
		{"memory that is not whole MiB", CodeInvalid, func(s *Spec) { s.Units[0].Limits.MemoryBytes = 1<<30 + 1 }},
		{"disk that is not whole MiB", CodeInvalid, func(s *Spec) { s.Units[0].Limits.DiskSizeBytes = 1<<30 + 7 }},
		{"ttl that is not whole minutes", CodeInvalid, func(s *Spec) { s.TTL = 90 * time.Second }},
		{"port zero", CodeInvalid, func(s *Spec) { s.Units[0].Ports = []Port{{Port: 0}} }},
		{"mount with no path", CodeInvalid, func(s *Spec) { s.Units[0].Mounts = []Mount{{Path: ""}} }},

		{"host network", CodeUnsupported, func(s *Spec) { s.Units[0].Net = NetHost }},
		{"no network", CodeUnsupported, func(s *Spec) { s.Units[0].Net = NetNone }},
		{"dns aliases", CodeUnsupported, func(s *Spec) { s.Units[0].Aliases = []string{"db"} }},
		{"host mount", CodeUnsupported, func(s *Spec) {
			s.Units[0].Mounts = []Mount{{HostPath: "/srv/cache", Path: "/opt/cache"}}
		}},
		{"chosen published port", CodeUnsupported, func(s *Spec) {
			s.Units[0].Ports = []Port{{Port: 8080, PublishedPort: 34011}}
		}},
		{"labels", CodeUnsupported, func(s *Spec) { s.Labels = map[string]string{"naoki.phase": "boot"} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := &fakeNode{provisionBody: runningEcosystem()}
			remote, _ := newFake(t, node)
			spec := goodSpec()
			tc.edit(&spec)

			_, err := remote.Provision(context.Background(), spec)
			if !IsCode(err, tc.want) {
				t.Fatalf("code = %q, want %q (err: %v)", CodeOf(err), tc.want, err)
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
	spec.Units[0].Limits.DiskSizeBytes = 20 << 30 // CapDiskLimit
	spec.TTL = 90 * time.Minute                   // CapTTL
	spec.Units[0].Net = NetBridge                 // CapBridgeNet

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
	want := Address{
		Host:          "10.88.0.4",
		PublishedHost: "nknode-03.example.internal",
		Endpoint:      "nknode-03.example.internal:34011",
		Ports: []PortBinding{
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
	remote, err := NewRemote(srv.URL)
	if err != nil {
		t.Fatalf("NewRemote: %v", err)
	}
	srv.Close()

	got, err := remote.Provision(context.Background(), goodSpec())
	if !IsCode(err, CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE (err: %v)", CodeOf(err), err)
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
	if !IsCode(err, CodeUnavailable) {
		t.Errorf("code = %q, want UNAVAILABLE", CodeOf(err))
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
	if !IsCode(err, CodeInternal) {
		t.Fatalf("code = %q, want INTERNAL", CodeOf(err))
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
	if !IsCode(err, CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE", CodeOf(err))
	}
	if got := err.Error(); !strings.Contains(got, "no free slot") {
		t.Errorf("message lost the node's reason: %q", got)
	}
}

// TestRemote_ExecErrorCarriesItsCode: the exec body is a 200 with an error
// field, the same shape trap as provision.
func TestRemote_ExecErrorCarriesItsCode(t *testing.T) {
	node := &fakeNode{execBody: WireExecResult{Error: "nkpod did not answer", Code: CodeUnavailable}}
	remote, _ := newFake(t, node)

	_, err := remote.Exec(context.Background(), "job-8f21:agent", Command{Argv: []string{"/bin/true"}})
	if !IsCode(err, CodeUnavailable) {
		t.Fatalf("code = %q, want UNAVAILABLE (err: %v)", CodeOf(err), err)
	}
}

// TestRemote_NonZeroExitIsAResult, not an error.
func TestRemote_NonZeroExitIsAResult(t *testing.T) {
	node := &fakeNode{execBody: WireExecResult{ExitCode: 7, Stderr: "boom"}}
	remote, _ := newFake(t, node)

	res, err := remote.Exec(context.Background(), "job-8f21:agent", Command{Argv: []string{"/bin/false"}})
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

	_, err := remote.Exec(context.Background(), "job-8f21", Command{Argv: []string{"/bin/true"}})
	if !IsCode(err, CodeInvalid) {
		t.Fatalf("code = %q, want INVALID", CodeOf(err))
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
		if _, err := execSeconds(ctx, "Exec", 0); !IsCode(err, CodeUnavailable) {
			t.Fatalf("code = %q, want UNAVAILABLE", CodeOf(err))
		}
	})
}

// TestRemote_ProvisionRequestMatchesTheFixture ties the driver to the frozen
// bytes: the request it builds must be the request in testdata/, or the fixture
// is freezing something nothing sends.
func TestRemote_ProvisionRequestMatchesTheFixture(t *testing.T) {
	remote, err := NewRemote("http://nknode.invalid")
	if err != nil {
		t.Fatalf("NewRemote: %v", err)
	}
	spec := Spec{
		Name: "job-8f21",
		TTL:  90 * time.Minute,
		Units: []Unit{{
			Name:       "agent",
			Image:      "ghcr.io/rosvelthq/naoki-agent:1.4.2",
			Net:        NetBridge,
			Ports:      []Port{{Port: 8080}, {Port: 9090, Protocol: "udp"}},
			Env:        map[string]string{"NAOKI_ROLE": "agent", "NAOKI_TICKET": "tkt_01JQ8"},
			Command:    []string{"/usr/bin/naoki-agent", "serve"},
			WorkingDir: "/workspace",
			Mounts: []Mount{
				{Path: "/workspace", Ephemeral: true},
				{Path: "/opt/cache", ReadOnly: true},
			},
			Limits: Limits{CPUCores: 2, MemoryBytes: 2 << 30, DiskSizeBytes: 20 << 30},
		}},
	}

	built, err := remote.provisionRequest(spec)
	if err != nil {
		t.Fatalf("provisionRequest: %v", err)
	}
	encoded, err := json.MarshalIndent(built, "", "  ")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "provision_request.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if string(encoded)+"\n" != string(want) {
		t.Errorf("the driver does not build the frozen request.\n--- fixture\n%s\n--- built\n%s", want, encoded)
	}
}

func TestNewRemote_RejectsAUselessURL(t *testing.T) {
	for _, bad := range []string{"", "   ", "nknode.internal", "ftp://nknode", "http://"} {
		if _, err := NewRemote(bad); !IsCode(err, CodeInvalid) {
			t.Errorf("NewRemote(%q) = %v, want INVALID", bad, err)
		}
	}
}

// TestRemote_DeclaresItself so a conformance failure in step 03 can name the
// driver that failed.
func TestRemote_DeclaresItself(t *testing.T) {
	remote, err := NewRemote("http://nknode.invalid")
	if err != nil {
		t.Fatalf("NewRemote: %v", err)
	}
	d := remote.Declaration()
	if d.Driver != "remote" {
		t.Errorf("driver = %q", d.Driver)
	}
	for _, c := range []Capability{CapTTL, CapBridgeNet, CapPublishedPorts, CapDiskLimit, CapTools} {
		if !d.Supports(c) {
			t.Errorf("does not declare %q", c)
		}
	}
	for _, c := range []Capability{
		CapNoNet, CapHostNet, CapAliases, CapHostMounts, CapFixedPublishedPorts,
		CapLabels, CapMaintenance, CapCopyPath, CapIncarnationRefs, CapFractionalCPU,
	} {
		if d.Supports(c) {
			t.Errorf("declares %q, which this protocol cannot honour", c)
		}
	}
}
