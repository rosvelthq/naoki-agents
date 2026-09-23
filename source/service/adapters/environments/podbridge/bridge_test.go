package podbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/ports/output/pod"
	"naokiagents/services/ecosystem"
)

func TestNewRejectsInvalidInputsAndUnrepresentableDeclarations(t *testing.T) {
	tests := []struct {
		name string
		d    pod.Driver
		decl ecosystem.Declaration
	}{
		{name: "nil driver", decl: ecosystem.Declaration{Driver: "fake"}},
		{name: "unnamed declaration", d: &fakeDriver{}},
		{name: "ttl", d: &fakeDriver{}, decl: ecosystem.Declaration{Driver: "fake", Capabilities: []ecosystem.Capability{ecosystem.CapTTL}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.d, tt.decl); err == nil {
				t.Fatal("New() error = nil")
			}
		})
	}
}

func TestProvisionRefusesUndeclaredGatedFieldsBeforeCallingDriver(t *testing.T) {
	for _, tt := range gateCases() {
		t.Run(tt.name, func(t *testing.T) {
			d := &fakeDriver{}
			b := newTestBridge(t, d, without(allCapabilities(), tt.cap))
			_, err := b.Provision(context.Background(), tt.spec())
			if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
				t.Fatalf("Provision() error = %v, want UNSUPPORTED", err)
			}
			if got := d.newCalls(); got != 0 {
				t.Fatalf("NewEcosystem calls = %d, want 0", got)
			}
		})
	}
}

func TestProvisionAcceptsDeclaredGatedFields(t *testing.T) {
	for _, tt := range gateCases() {
		t.Run(tt.name, func(t *testing.T) {
			d := &fakeDriver{reachable: "unit.internal"}
			caps := allCapabilities()
			// New intentionally rejects TTL; mutate the package-private bridge in
			// this test to prove Provision keeps the gate ready if that rule changes.
			b := newTestBridge(t, d, without(caps, ecosystem.CapTTL))
			if tt.cap == ecosystem.CapTTL {
				b.decl.Capabilities = append(b.decl.Capabilities, ecosystem.CapTTL)
			}
			if _, err := b.Provision(context.Background(), tt.spec()); err != nil {
				t.Fatalf("Provision() error = %v", err)
			}
		})
	}
}

func TestProvisionRejectsInvalidSpecsBeforeCallingDriver(t *testing.T) {
	tests := []struct {
		name string
		spec func() ecosystem.Spec
	}{
		{name: "no units", spec: func() ecosystem.Spec { return ecosystem.Spec{Name: "demo"} }},
		{name: "empty unit name", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Name = ""; return s }},
		{name: "duplicate unit name", spec: func() ecosystem.Spec { s := validSpec(); s.Units = append(s.Units, s.Units[0]); return s }},
		{name: "empty image", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Image = ""; return s }},
		{name: "invalid network", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Net = "mystery"; return s }},
		{name: "negative cpu", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Limits.CPUMillis = -1; return s }},
		{name: "negative memory", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Limits.MemoryMiB = -1; return s }},
		{name: "negative disk", spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Limits.DiskMiB = -1; return s }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &fakeDriver{}
			b := newTestBridge(t, d, allCapabilities())
			_, err := b.Provision(context.Background(), tt.spec())
			if !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
				t.Fatalf("Provision() error = %v, want INVALID", err)
			}
			if got := d.newCalls(); got != 0 {
				t.Fatalf("NewEcosystem calls = %d, want 0", got)
			}
		})
	}
}

func TestFailedBootRollsBackWithoutRegistering(t *testing.T) {
	d := &fakeDriver{failBootName: "two", bootErr: pod.ErrResourceExhausted}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Units = append(spec.Units, ecosystem.Unit{Name: "two", Image: "image:two", Net: ecosystem.NetNone})

	got, err := b.Provision(context.Background(), spec)
	if !ecosystem.IsCode(err, ecosystem.CodeExhausted) {
		t.Fatalf("Provision() error = %v, want EXHAUSTED", err)
	}
	if !reflect.DeepEqual(got, ecosystem.Provisioned{}) {
		t.Fatalf("Provision() = %#v, want zero value", got)
	}
	if got := d.disconnects(); got != 1 {
		t.Fatalf("Disconnect calls = %d, want 1", got)
	}
	if _, err := b.Inspect(context.Background(), "demo-00000001"); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("Inspect() error = %v, want NOT_FOUND", err)
	}
}

func TestUnnamedBootedPodRollsBack(t *testing.T) {
	d := &fakeDriver{emptyRefName: "one"}
	b := newTestBridge(t, d, allCapabilities())
	got, err := b.Provision(context.Background(), validSpec())
	if !ecosystem.IsCode(err, ecosystem.CodeInternal) {
		t.Fatalf("Provision() error = %v, want INTERNAL", err)
	}
	if !reflect.DeepEqual(got, ecosystem.Provisioned{}) {
		t.Fatalf("Provision() = %#v, want zero value", got)
	}
	if got := d.disconnects(); got != 1 {
		t.Fatalf("Disconnect calls = %d, want 1", got)
	}
}

func TestSuccessfulProvisionRegistersOrderedUnitsForInspect(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Units = append(spec.Units, ecosystem.Unit{Name: "two", Image: "image:two", Net: ecosystem.NetNone})
	created, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	inspected, err := b.Inspect(context.Background(), created.Ref)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if got, want := unitNames(inspected.Units), []string{"one", "two"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unit order = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(inspected, created) {
		t.Fatalf("Inspect() = %#v, want %#v", inspected, created)
	}
}

func TestIncarnationRefsDoNotRebindAfterDestroy(t *testing.T) {
	d := &fakeDriver{}
	n := 0
	b, err := New(d, ecosystem.Declaration{Driver: "fake", Capabilities: allCapabilities()}, WithRefs(func() string {
		n++
		return fmt.Sprintf("%08x", n)
	}))
	if err != nil {
		t.Fatal(err)
	}
	first, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Destroy(context.Background(), first.Ref); err != nil {
		t.Fatal(err)
	}
	second, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	if first.Ref == second.Ref {
		t.Fatalf("refs are equal: %q", first.Ref)
	}
	if _, err := b.Inspect(context.Background(), first.Ref); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("old Inspect() error = %v, want NOT_FOUND", err)
	}
	if _, err := b.Inspect(context.Background(), second.Ref); err != nil {
		t.Fatalf("new Inspect() error = %v", err)
	}
}

func TestUnreportableAddressRollsBackProvision(t *testing.T) {
	d := &fakeDriver{reachableErr: errors.New("address lookup failed")}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Units[0].Ports = []ecosystem.Port{{Port: 8080}}
	got, err := b.Provision(context.Background(), spec)
	if !ecosystem.IsCode(err, ecosystem.CodeInternal) {
		t.Fatalf("Provision() error = %v, want INTERNAL", err)
	}
	if !reflect.DeepEqual(got, ecosystem.Provisioned{}) {
		t.Fatalf("Provision() = %#v, want zero value", got)
	}
	if got := d.disconnects(); got != 1 {
		t.Fatalf("Disconnect calls = %d, want 1", got)
	}
}

func TestAddressMapsDeclaredPortsAndDefaultsProtocolAndPublishedPort(t *testing.T) {
	d := &fakeDriver{reachable: "one.internal"}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Units[0].Ports = []ecosystem.Port{
		{Port: 8080},
		{Port: 5353, PublishedPort: 15353, Protocol: "udp"},
	}
	created, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	want := ecosystem.Address{
		Host: "one.internal",
		Ports: []ecosystem.PortBinding{
			{UnitPort: 8080, PublishedPort: 8080, Protocol: "tcp"},
			{UnitPort: 5353, PublishedPort: 15353, Protocol: "udp"},
		},
	}
	if got := created.Units[0].Address; !reflect.DeepEqual(got, want) {
		t.Fatalf("Address = %#v, want %#v", got, want)
	}
}

// A driver that really republishes a port has to be able to say so, and one
// that does not must not have a number invented for it. Both halves are the
// same test because the only difference between them is the declaration.
func TestPublishedPortComesFromTheDriverOnlyWhenDeclared(t *testing.T) {
	for _, tt := range []struct {
		name      string
		caps      []ecosystem.Capability
		published uint16
	}{
		{name: "declared", caps: append(allCapabilities(), ecosystem.CapPublishedPorts), published: 19090},
		{name: "not declared", caps: allCapabilities(), published: 8080},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := &fakeDriver{reachable: "one.internal:19090"}
			b := newTestBridge(t, d, tt.caps)
			spec := validSpec()
			spec.Units[0].Ports = []ecosystem.Port{{Port: 8080}}

			created, err := b.Provision(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			want := ecosystem.Address{
				Host:  "one.internal",
				Ports: []ecosystem.PortBinding{{UnitPort: 8080, PublishedPort: tt.published, Protocol: "tcp"}},
			}
			if got := created.Units[0].Address; !reflect.DeepEqual(got, want) {
				t.Fatalf("Address = %#v, want %#v", got, want)
			}
		})
	}
}

// An address the driver reports without a port is still an address: the host is
// the part a caller cannot work without, and dropping it over a missing colon
// would be the worse answer.
func TestAddressWithoutAPortKeepsTheHost(t *testing.T) {
	d := &fakeDriver{reachable: "one.internal"}
	b := newTestBridge(t, d, append(allCapabilities(), ecosystem.CapPublishedPorts))
	spec := validSpec()
	spec.Units[0].Ports = []ecosystem.Port{{Port: 8080}}

	created, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	want := ecosystem.Address{
		Host:  "one.internal",
		Ports: []ecosystem.PortBinding{{UnitPort: 8080, PublishedPort: 8080, Protocol: "tcp"}},
	}
	if got := created.Units[0].Address; !reflect.DeepEqual(got, want) {
		t.Fatalf("Address = %#v, want %#v", got, want)
	}
}

// Labels are the caller's map. A driver that stamps its own onto what it was
// handed would leak them into the spec of every other unit in the ecosystem.
func TestEachUnitGetsItsOwnLabelMap(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	labels := map[string]string{"naoki.phase": "environment"}
	spec := validSpec()
	spec.Labels = labels
	spec.Units = append(spec.Units, ecosystem.Unit{Name: "second", Image: "img", Net: ecosystem.NetBridge})

	if _, err := b.Provision(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	seen := d.bootedSpecs()
	if len(seen) != 2 {
		t.Fatalf("booted %d units, want 2", len(seen))
	}
	seen[0].Labels["stamped"] = "by the driver"
	if _, leaked := seen[1].Labels["stamped"]; leaked {
		t.Fatal("a label stamped on one unit reached its sibling")
	}
	if _, leaked := labels["stamped"]; leaked {
		t.Fatal("a label stamped by the driver reached the caller's map")
	}
}

func TestExecValidatesRefsReturnsExitResultsAndHonoursTimeout(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	if _, err := b.Exec(context.Background(), "missing", ecosystem.Command{Argv: []string{"true"}}); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("unknown ref error = %v, want NOT_FOUND", err)
	}
	if _, err := b.Exec(context.Background(), "missing", ecosystem.Command{}); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
		t.Fatalf("empty argv error = %v, want INVALID", err)
	}
	created, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	ref := created.Units[0].Ref
	d.setExec(pod.ExecResult{ExitCode: 23, Stdout: "out", Stderr: "err"}, nil, false)
	got, err := b.Exec(context.Background(), ref, ecosystem.Command{Argv: []string{"exit", "23"}})
	if err != nil {
		t.Fatalf("non-zero exit error = %v", err)
	}
	if want := (ecosystem.ExecResult{ExitCode: 23, Stdout: "out", Stderr: "err"}); got != want {
		t.Fatalf("Exec() = %#v, want %#v", got, want)
	}

	d.setExec(pod.ExecResult{}, nil, true)
	_, err = b.Exec(context.Background(), ref, ecosystem.Command{Argv: []string{"wait"}, Timeout: 5 * time.Millisecond})
	if !ecosystem.IsCode(err, ecosystem.CodeInternal) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed Exec() error = %v, want INTERNAL wrapping deadline", err)
	}
}

func TestDestroyIsIdempotentAndForgetsBeforeDisconnect(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	if err := b.Destroy(context.Background(), "missing"); err != nil {
		t.Fatalf("Destroy(missing) = %v", err)
	}
	created, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Destroy(context.Background(), created.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Inspect(context.Background(), created.Ref); !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("Inspect() error = %v, want NOT_FOUND", err)
	}
	if err := b.Destroy(context.Background(), created.Ref); err != nil {
		t.Fatalf("second Destroy() = %v", err)
	}
	if got := d.disconnects(); got != 1 {
		t.Fatalf("Disconnect calls = %d, want 1", got)
	}
}

func TestInspectMapsDisconnectedAndRejectsUnknownStatus(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	created, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	p := d.pod("one")
	p.setStatus(pod.StatusDisconnected)
	got, err := b.Inspect(context.Background(), created.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != ecosystem.StatusDisconnected || got.Units[0].Status != ecosystem.StatusDisconnected {
		t.Fatalf("Inspect() statuses = %q/%q, want disconnected", got.Status, got.Units[0].Status)
	}
	p.setStatus(pod.Status("UNKNOWN"))
	if _, err := b.Inspect(context.Background(), created.Ref); !ecosystem.IsCode(err, ecosystem.CodeInternal) {
		t.Fatalf("Inspect() error = %v, want INTERNAL", err)
	}
}

func TestOptionalInterfacesGateAndDelegate(t *testing.T) {
	d := &fakeDriver{}
	unsupported := newTestBridge(t, d, []ecosystem.Capability{ecosystem.CapNoNet})
	if _, err := unsupported.RunTool(context.Background(), "x", "tool", nil); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("RunTool() error = %v, want UNSUPPORTED", err)
	}
	if err := unsupported.CopyPath(context.Background(), "x", "y", "/tmp/x"); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("CopyPath() error = %v, want UNSUPPORTED", err)
	}
	if _, err := unsupported.List(context.Background(), nil); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("List() error = %v, want UNSUPPORTED", err)
	}
	if err := unsupported.Remove(context.Background(), "x"); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("Remove() error = %v, want UNSUPPORTED", err)
	}
	if err := unsupported.PruneOrphanNets(context.Background()); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("PruneOrphanNets() error = %v, want UNSUPPORTED", err)
	}

	d = &fakeDriver{
		withTools:  true,
		toolResult: pod.ToolResult{OK: true, Content: "done"},
		listed:     []pod.Listed{{ID: "orphan", Labels: map[string]string{"job": "1"}, CreatedAt: time.Unix(10, 0)}},
		removeErr:  pod.ErrPodNotFound,
	}
	b := newTestBridge(t, d, allCapabilities())
	created, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	ref := created.Units[0].Ref
	tool, err := b.RunTool(context.Background(), ref, "read", []byte(`{"path":"x"}`))
	if err != nil || tool.Content != "done" {
		t.Fatalf("RunTool() = %#v, %v", tool, err)
	}
	if err := b.CopyPath(context.Background(), ref, ref, "/workspace"); err != nil {
		t.Fatalf("CopyPath() = %v", err)
	}
	listed, err := b.List(context.Background(), map[string]string{"job": "1"})
	if err != nil || len(listed) != 1 || listed[0].Ref != "orphan" {
		t.Fatalf("List() = %#v, %v", listed, err)
	}
	if err := b.Remove(context.Background(), "orphan"); err != nil {
		t.Fatalf("Remove(not found) = %v", err)
	}
	if err := b.PruneOrphanNets(context.Background()); err != nil {
		t.Fatalf("PruneOrphanNets() = %v", err)
	}
	if copyCalls, listCalls, removeCalls, pruneCalls := d.operationCalls(); copyCalls != 1 || listCalls != 1 || removeCalls != 1 || pruneCalls != 1 {
		t.Fatalf("delegate calls = copy:%d list:%d remove:%d prune:%d", copyCalls, listCalls, removeCalls, pruneCalls)
	}
}

func TestMapErrPreservesSentinelAndExistingClassification(t *testing.T) {
	mapped := mapErr("Inspect", fmt.Errorf("lookup: %w", pod.ErrPodNotFound))
	if !ecosystem.IsCode(mapped, ecosystem.CodeNotFound) {
		t.Fatalf("mapErr() = %v, want NOT_FOUND", mapped)
	}
	if !errors.Is(mapped, pod.ErrPodNotFound) {
		t.Fatalf("errors.Is(%v, ErrPodNotFound) = false", mapped)
	}
	coded := ecosystem.Errorf(ecosystem.CodeConflict, "driver", "already exists")
	if got := mapErr("Provision", coded); got != coded {
		t.Fatalf("mapErr() did not preserve coded error: %p != %p", got, coded)
	}
}

func TestDeclarationReturnsCapabilityCopy(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, []ecosystem.Capability{ecosystem.CapNoNet, ecosystem.CapTools})
	first := b.Declaration()
	first.Capabilities[0] = ecosystem.CapTTL
	second := b.Declaration()
	if second.Capabilities[0] != ecosystem.CapNoNet {
		t.Fatalf("second declaration was mutated: %#v", second.Capabilities)
	}
}

type gateCase struct {
	name string
	cap  ecosystem.Capability
	spec func() ecosystem.Spec
}

func gateCases() []gateCase {
	return []gateCase{
		{name: "ttl", cap: ecosystem.CapTTL, spec: func() ecosystem.Spec { s := validSpec(); s.TTL = time.Minute; return s }},
		{name: "labels", cap: ecosystem.CapLabels, spec: func() ecosystem.Spec { s := validSpec(); s.Labels = map[string]string{"job": "1"}; return s }},
		{name: "aliases", cap: ecosystem.CapAliases, spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Aliases = []string{"api"}; return s }},
		{name: "boot command", cap: ecosystem.CapBootCommand, spec: func() ecosystem.Spec {
			s := validSpec()
			s.Units[0].Command = []string{"/bin/sh", "-c", "sleep 1"}
			return s
		}},
		{name: "boot working dir", cap: ecosystem.CapBootCommand, spec: func() ecosystem.Spec {
			s := validSpec()
			s.Units[0].WorkingDir = "/workspace"
			return s
		}},
		{name: "host mounts", cap: ecosystem.CapHostMounts, spec: func() ecosystem.Spec {
			s := validSpec()
			s.Units[0].Mounts = []ecosystem.Mount{{HostPath: "/host", Path: "/guest"}}
			return s
		}},
		{name: "fixed published ports", cap: ecosystem.CapFixedPublishedPorts, spec: func() ecosystem.Spec {
			s := validSpec()
			s.Units[0].Ports = []ecosystem.Port{{Port: 80, PublishedPort: 8080}}
			return s
		}},
		{name: "fractional cpu", cap: ecosystem.CapFractionalCPU, spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Limits.CPUMillis = 500; return s }},
		{name: "disk limit", cap: ecosystem.CapDiskLimit, spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Limits.DiskMiB = 100; return s }},
		{name: "no network", cap: ecosystem.CapNoNet, spec: func() ecosystem.Spec { return validSpec() }},
		{name: "bridge network", cap: ecosystem.CapBridgeNet, spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Net = ecosystem.NetBridge; return s }},
		{name: "host network", cap: ecosystem.CapHostNet, spec: func() ecosystem.Spec { s := validSpec(); s.Units[0].Net = ecosystem.NetHost; return s }},
	}
}

func validSpec() ecosystem.Spec {
	return ecosystem.Spec{Name: "Demo", Units: []ecosystem.Unit{{Name: "one", Image: "image:one", Net: ecosystem.NetNone}}}
}

func allCapabilities() []ecosystem.Capability {
	return []ecosystem.Capability{
		ecosystem.CapNoNet,
		ecosystem.CapFractionalCPU,
		ecosystem.CapBridgeNet,
		ecosystem.CapHostNet,
		ecosystem.CapAliases,
		ecosystem.CapBootCommand,
		ecosystem.CapHostMounts,
		ecosystem.CapFixedPublishedPorts,
		ecosystem.CapLabels,
		ecosystem.CapDiskLimit,
		ecosystem.CapIncarnationRefs,
		ecosystem.CapMaintenance,
		ecosystem.CapTools,
		ecosystem.CapCopyPath,
		ecosystem.CapDialAddress,
		ecosystem.CapExistenceCheck,
	}
}

func without(caps []ecosystem.Capability, omitted ecosystem.Capability) []ecosystem.Capability {
	out := make([]ecosystem.Capability, 0, len(caps))
	for _, capability := range caps {
		if capability != omitted {
			out = append(out, capability)
		}
	}
	return out
}

func newTestBridge(t *testing.T, d *fakeDriver, caps []ecosystem.Capability) *Bridge {
	t.Helper()
	b, err := New(d, ecosystem.Declaration{Driver: "fake", Capabilities: caps}, WithRefs(func() string { return "00000001" }))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return b
}

func unitNames(units []ecosystem.ProvisionedUnit) []string {
	out := make([]string, len(units))
	for i, unit := range units {
		out[i] = unit.Name
	}
	return out
}

type fakeDriver struct {
	mu sync.Mutex

	newEcosystemCalls int
	ecosystems        []*fakeEco
	booted            []pod.Spec
	operatorExecs     []string
	byName            map[string]*fakePod
	failBootName      string
	bootErr           error
	emptyRefName      string
	disconnectCalls   int
	disconnectErr     error
	reachable         string
	reachableErr      error
	reachableAsked    []string
	exists            bool
	existsErr         error
	existsAsked       []string
	execResult        pod.ExecResult
	execErr           error
	execBlocks        bool
	withTools         bool
	toolResult        pod.ToolResult
	toolErr           error
	listed            []pod.Listed
	listErr           error
	removeErr         error
	pruneErr          error
	copyErr           error
	copyCalls         int
	listCalls         int
	removeCalls       int
	pruneCalls        int
}

func (d *fakeDriver) NewEcosystem(id pod.EcosystemID) pod.Ecosystem {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.newEcosystemCalls++
	e := &fakeEco{driver: d, id: id, pods: make(map[string]pod.Pod)}
	d.ecosystems = append(d.ecosystems, e)
	if d.byName == nil {
		d.byName = make(map[string]*fakePod)
	}
	return e
}

// bootedSpecs returns every pod.Spec this driver was handed, in boot order.
func (d *fakeDriver) bootedSpecs() []pod.Spec {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]pod.Spec(nil), d.booted...)
}

func (d *fakeDriver) List(context.Context, map[string]string) ([]pod.Listed, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.listCalls++
	return append([]pod.Listed(nil), d.listed...), d.listErr
}

func (d *fakeDriver) Remove(context.Context, string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removeCalls++
	return d.removeErr
}

// Exec is the driver's Operator, addressing by runtime id. It used to panic, to
// assert the bridge always went through the Pod. That assertion was right for the
// old design and is wrong for this one: a ref the bridge has forgotten — a
// released preview, reached from a later request — has nowhere else to go. So the
// fake now behaves like a real driver instead: it knows the ids it issued and
// rejects the rest, which is what keeps the fallback from guessing.
func (d *fakeDriver) Exec(_ context.Context, runtimeID string, argv []string, workdir string) (pod.ExecResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.operatorExecs = append(d.operatorExecs, runtimeID)
	known := false
	for _, p := range d.byName {
		if p.ref == runtimeID {
			known = true
			break
		}
	}
	if !known {
		return pod.ExecResult{}, pod.ErrPodNotFound
	}
	return d.execResult, d.execErr
}

// operatorExecsSeen is every runtime id the Operator was asked about.
func (d *fakeDriver) operatorExecsSeen() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.operatorExecs...)
}

func (d *fakeDriver) ReachableAddr(_ context.Context, runtimeID string, ecosystemID pod.EcosystemID, port int) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reachableAsked = append(d.reachableAsked, fmt.Sprintf("%s|%s|%d", runtimeID, ecosystemID, port))
	return d.reachable, d.reachableErr
}

func (d *fakeDriver) addressesAsked() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.reachableAsked...)
}

// Exists is the legacy ExistenceReader. A driver that has it asks something
// outside this process; the fake records the id so a test can prove which one.
func (d *fakeDriver) Exists(_ context.Context, id string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.existsAsked = append(d.existsAsked, id)
	return d.exists, d.existsErr
}

func (d *fakeDriver) existenceAsked() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.existsAsked...)
}

func (d *fakeDriver) CopyPath(context.Context, string, string, string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.copyCalls++
	return d.copyErr
}

func (d *fakeDriver) PruneOrphanNets(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pruneCalls++
	return d.pruneErr
}

func (d *fakeDriver) Close() error { return nil }

func (d *fakeDriver) newCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.newEcosystemCalls
}

func (d *fakeDriver) disconnects() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.disconnectCalls
}

func (d *fakeDriver) pod(name string) *fakePod {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.byName[name]
}

func (d *fakeDriver) setExec(result pod.ExecResult, err error, blocks bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execResult = result
	d.execErr = err
	d.execBlocks = blocks
}

func (d *fakeDriver) operationCalls() (int, int, int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.copyCalls, d.listCalls, d.removeCalls, d.pruneCalls
}

type fakeEco struct {
	mu           sync.Mutex
	driver       *fakeDriver
	id           pod.EcosystemID
	pods         map[string]pod.Pod
	disconnected bool
}

func (e *fakeEco) ID() pod.EcosystemID { return e.id }

func (e *fakeEco) Boot(_ context.Context, key string, spec pod.Spec) (pod.Pod, error) {
	e.driver.mu.Lock()
	if key == e.driver.failBootName {
		err := e.driver.bootErr
		e.driver.mu.Unlock()
		return nil, err
	}
	ref := "runtime-" + key
	if key == e.driver.emptyRefName {
		ref = ""
	}
	p := &fakePod{driver: e.driver, key: key, ref: ref, spec: spec, status: pod.StatusActive}
	e.driver.booted = append(e.driver.booted, spec)
	e.driver.byName[key] = p
	withTools := e.driver.withTools
	e.driver.mu.Unlock()
	var out pod.Pod = p
	if withTools {
		out = &fakeToolPod{fakePod: p}
	}
	e.mu.Lock()
	e.pods[key] = out
	e.mu.Unlock()
	return out, nil
}

func (e *fakeEco) Get(key string) (pod.Pod, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.pods[key]
	if !ok {
		return nil, pod.ErrPodNotFound
	}
	return p, nil
}

func (e *fakeEco) Pods() map[string]pod.Pod {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]pod.Pod, len(e.pods))
	for key, p := range e.pods {
		out[key] = p
	}
	return out
}

func (e *fakeEco) Release(key string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.pods, key)
	return nil
}

func (e *fakeEco) Disconnect() error {
	e.mu.Lock()
	if e.disconnected {
		e.mu.Unlock()
		return nil
	}
	e.disconnected = true
	pods := make([]pod.Pod, 0, len(e.pods))
	for _, p := range e.pods {
		pods = append(pods, p)
	}
	e.mu.Unlock()
	for _, p := range pods {
		_ = p.Disconnect()
	}
	e.driver.mu.Lock()
	e.driver.disconnectCalls++
	err := e.driver.disconnectErr
	e.driver.mu.Unlock()
	return err
}

type fakePod struct {
	mu     sync.Mutex
	driver *fakeDriver
	key    string
	ref    string
	spec   pod.Spec
	status pod.Status
}

func (p *fakePod) Key() string    { return p.key }
func (p *fakePod) Ref() string    { return p.ref }
func (p *fakePod) Spec() pod.Spec { return p.spec }

func (p *fakePod) Exec(ctx context.Context, _ []string, _ string) (pod.ExecResult, error) {
	p.driver.mu.Lock()
	result, err, blocks := p.driver.execResult, p.driver.execErr, p.driver.execBlocks
	p.driver.mu.Unlock()
	if blocks {
		<-ctx.Done()
		return pod.ExecResult{}, ctx.Err()
	}
	return result, err
}

func (p *fakePod) Status() pod.Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *fakePod) Disconnect() error {
	p.setStatus(pod.StatusDisconnected)
	return nil
}

func (p *fakePod) setStatus(status pod.Status) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = status
}

type fakeToolPod struct{ *fakePod }

func (p *fakeToolPod) RunTool(context.Context, string, json.RawMessage) (pod.ToolResult, error) {
	p.driver.mu.Lock()
	defer p.driver.mu.Unlock()
	return p.driver.toolResult, p.driver.toolErr
}

// TestShippedDeclarationsAreUsable: the four declarations this package ships
// are data, and data goes stale. A declaration that New refuses, or that names
// a capability twice, or that has no driver name, would only be discovered the
// next time somebody wired that driver — which for awslambda could be months.
func TestShippedDeclarationsAreUsable(t *testing.T) {
	for _, decl := range []ecosystem.Declaration{Docker, MicroVM, AWSLambda, Mock} {
		t.Run(decl.Driver, func(t *testing.T) {
			if _, err := New(&fakeDriver{}, decl); err != nil {
				t.Fatalf("New() error = %v", err)
			}
			seen := make(map[ecosystem.Capability]bool, len(decl.Capabilities))
			for _, capability := range decl.Capabilities {
				if capability == "" {
					t.Error("declares an empty capability")
				}
				if seen[capability] {
					t.Errorf("declares %q twice", capability)
				}
				seen[capability] = true
			}
		})
	}
}

// TestStableRefsUseTheNameAndStopClaimingIncarnations is the addressing the
// product actually has. The environments proxy resolves an upstream with the
// environment row's database id, and the docker driver derives its network name
// from it, so a ref with a random suffix creates a network nobody looks for.
// Stable refs fix that — and the bridge must stop claiming a guarantee it just
// gave up, without the caller having to remember to edit the declaration.
func TestStableRefsUseTheNameAndStopClaimingIncarnations(t *testing.T) {
	d := &fakeDriver{}
	b, err := New(d, ecosystem.Declaration{Driver: "fake", Capabilities: allCapabilities()}, WithStableRefs())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if b.Declaration().Supports(ecosystem.CapIncarnationRefs) {
		t.Error("stable refs still declare incarnation refs, which is the lie this exists to remove")
	}

	spec := validSpec() // Spec.Name is "Demo"
	got, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ref != "Demo" {
		t.Fatalf("ref = %q, want the Spec.Name verbatim: teardown addresses the ecosystem "+
			"by the id it stored, so anything but verbatim diverges for any name that is "+
			"not already lowercase", got.Ref)
	}

	// Provisioning the same name again while it is live is a conflict, not a
	// second ecosystem quietly sharing one ref.
	if _, err := b.Provision(context.Background(), spec); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
		t.Fatalf("second Provision = %v, want INVALID", err)
	}

	// And after a destroy the same ref comes back, which is exactly what
	// CapIncarnationRefs would have forbidden. Asserting it keeps the trade
	// visible instead of leaving it in a comment.
	if err := b.Destroy(context.Background(), got.Ref); err != nil {
		t.Fatal(err)
	}
	again, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if again.Ref != got.Ref {
		t.Fatalf("ref after re-provision = %q, want the same %q", again.Ref, got.Ref)
	}
}

// TestStableRefsNeedAName: without a name every ecosystem would answer to the
// same ref, which is worse than refusing.
func TestStableRefsNeedAName(t *testing.T) {
	d := &fakeDriver{}
	b, err := New(d, ecosystem.Declaration{Driver: "fake", Capabilities: allCapabilities()}, WithStableRefs())
	if err != nil {
		t.Fatal(err)
	}
	spec := validSpec()
	spec.Name = "   "
	if _, err := b.Provision(context.Background(), spec); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
		t.Fatalf("Provision = %v, want INVALID", err)
	}
}

// TestExecReachesAReleasedEcosystemThroughTheDriver is the shape the preview path
// needs and the old design could not express. It boots, lets go — which is what
// the legacy port's Release did, and what the contract has no verb for because a
// caller that stops caring simply stops holding the ref — and then execs from what
// is effectively a later request.
func TestExecReachesAReleasedEcosystemThroughTheDriver(t *testing.T) {
	d := &fakeDriver{execResult: pod.ExecResult{ExitCode: 7, Stdout: "from the operator"}}
	b := newTestBridge(t, d, allCapabilities())
	got, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	unitRef := got.Units[0].Ref

	// Let go of it the way the product does: the units keep running, this process
	// stops tracking them.
	b.mu.Lock()
	delete(b.ecosystems, got.Ref)
	delete(b.units, unitRef)
	b.mu.Unlock()

	res, err := b.Exec(context.Background(), unitRef, ecosystem.Command{Argv: []string{"/bin/true"}})
	if err != nil {
		t.Fatalf("Exec on a released ref: %v", err)
	}
	if res.ExitCode != 7 || res.Stdout != "from the operator" {
		t.Errorf("result = %+v, want the driver's answer", res)
	}
	if seen := d.operatorExecsSeen(); len(seen) != 1 || seen[0] != string(unitRef) {
		t.Errorf("operator saw %v, want exactly the unit ref", seen)
	}
}

// And the fallback must not turn into guessing: an id the driver never issued is
// still refused, because the driver is where that knowledge lives.
func TestExecStillRefusesARefNobodyIssued(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	_, err := b.Exec(context.Background(), "never-issued", ecosystem.Command{Argv: []string{"/bin/true"}})
	if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		t.Fatalf("Exec = %v, want NOT_FOUND", err)
	}
}

// TestDestroyDelegatesAnUnknownRefToTheDriver was here and is superseded by
// TestDestroyFindsAForgottenEcosystemByLabel and
// TestDestroyDelegatesWholeWhenItCannotLookUp, which assert the same thing — a ref
// the registry does not know reaches the driver — once per route instead of once for
// a single route that no longer exists.

// A driver that says the thing is already gone means the job is done, on both
// routes. The contract's Destroy is idempotent and a reconciler must not have to tell
// "gone" from "broken" on every sweep.
func TestDestroyTreatsGoneAsDone(t *testing.T) {
	t.Run("by label", func(t *testing.T) {
		d := &fakeDriver{listed: []pod.Listed{{ID: "ctr-1"}}, removeErr: pod.ErrPodNotFound}
		b := newTestBridge(t, d, allCapabilities())
		if err := b.Destroy(context.Background(), "env-row-1"); err != nil {
			t.Fatalf("Destroy = %v, want nil", err)
		}
	})
	t.Run("delegated whole", func(t *testing.T) {
		d := &fakeDriver{removeErr: pod.ErrPodNotFound}
		b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapMaintenance))
		if err := b.Destroy(context.Background(), "proj-1"); err != nil {
			t.Fatalf("Destroy = %v, want nil", err)
		}
	})
	t.Run("nothing matched the label", func(t *testing.T) {
		// An empty listing means the ecosystem is already gone, not that the lookup
		// failed. Reporting an error here would make every second teardown noisy.
		d := &fakeDriver{}
		b := newTestBridge(t, d, allCapabilities())
		if err := b.Destroy(context.Background(), "env-row-1"); err != nil {
			t.Fatalf("Destroy = %v, want nil", err)
		}
	})
}

// But a real failure must not be swallowed on either route, or teardown reports
// success over a preview that is still running and still costing money.
func TestDestroySurfacesARealDriverFailure(t *testing.T) {
	t.Run("by label", func(t *testing.T) {
		d := &fakeDriver{listed: []pod.Listed{{ID: "ctr-1"}}, removeErr: pod.ErrDriverUnavailable}
		b := newTestBridge(t, d, allCapabilities())
		if err := b.Destroy(context.Background(), "env-row-1"); !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("Destroy = %v, want UNAVAILABLE", err)
		}
	})
	t.Run("delegated whole", func(t *testing.T) {
		d := &fakeDriver{removeErr: pod.ErrDriverUnavailable}
		b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapMaintenance))
		if err := b.Destroy(context.Background(), "proj-1"); !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("Destroy = %v, want UNAVAILABLE", err)
		}
	})
	t.Run("the listing itself failed", func(t *testing.T) {
		// Not being able to look up is not the same as nothing being there.
		d := &fakeDriver{listErr: pod.ErrDriverUnavailable}
		b := newTestBridge(t, d, allCapabilities())
		if err := b.Destroy(context.Background(), "env-row-1"); !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("Destroy = %v, want UNAVAILABLE", err)
		}
	})
}

// TestExecUsesThePodForARefItStillKnows restores, as an assertion, what the fake's
// panic used to enforce. The Pod is the only thing that knows whether it is still
// active, so a ref the bridge is tracking must go through it — the Operator would
// happily exec into a container the ecosystem has already disconnected.
func TestExecUsesThePodForARefItStillKnows(t *testing.T) {
	d := &fakeDriver{execResult: pod.ExecResult{ExitCode: 1, Stdout: "from the pod"}}
	b := newTestBridge(t, d, allCapabilities())
	got, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}

	res, err := b.Exec(context.Background(), got.Units[0].Ref, ecosystem.Command{Argv: []string{"/bin/true"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "from the pod" {
		t.Errorf("stdout = %q, want the pod's answer", res.Stdout)
	}
	if seen := d.operatorExecsSeen(); len(seen) != 0 {
		t.Errorf("the Operator was asked about %v for a ref the bridge is tracking", seen)
	}
}

// TestStableRefsAreVerbatimNotSanitized is the shape that made this a bug worth a
// test of its own: a UUID-shaped id survives sanitizing unchanged, so a test
// written against one would have passed either way. These do not.
func TestStableRefsAreVerbatimNotSanitized(t *testing.T) {
	for _, name := range []string{
		"01A0A659-0B18-7B2B", // uppercase hex, as some id schemes emit
		"env_row_1",          // underscores
		"Preview.Ticket.42",  // dots
	} {
		t.Run(name, func(t *testing.T) {
			d := &fakeDriver{}
			b, err := New(d, ecosystem.Declaration{Driver: "fake", Capabilities: allCapabilities()}, WithStableRefs())
			if err != nil {
				t.Fatal(err)
			}
			spec := validSpec()
			spec.Name = name
			got, err := b.Provision(context.Background(), spec)
			if err != nil {
				t.Fatal(err)
			}
			if string(got.Ref) != name {
				t.Errorf("ref = %q, want %q verbatim", got.Ref, name)
			}
			// And the driver must receive the same string, because that is what it
			// derives its own resource names from.
			if len(d.bootedSpecs()) != 1 || string(d.bootedSpecs()[0].EcosystemID) != name {
				t.Errorf("driver got EcosystemID %q, want %q", d.bootedSpecs()[0].EcosystemID, name)
			}
		})
	}
}

// TestUnitLabelsMergeOverTheEcosystemsOwn: the legacy port only ever had per-unit
// labels — the preview path stamps naoki.service differently on each container —
// so the bridge has to carry both, and a key the unit names has to win.
func TestUnitLabelsMergeOverTheEcosystemsOwn(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Labels = map[string]string{"naoki.phase": "environment", "naoki.service": "shared"}
	spec.Units[0].Labels = map[string]string{"naoki.service": "web", "naoki.repo_key": "o/r"}

	if _, err := b.Provision(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	got := d.bootedSpecs()[0].Labels
	want := map[string]string{
		"naoki.phase":    "environment",
		"naoki.service":  "web", // the unit's own wins
		"naoki.repo_key": "o/r",
		// The bridge's own, so it can find this unit again from another process.
		EcosystemLabel: "demo-00000001",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
}

// And a per-unit label is gated by the same capability, or it is a drop the
// declaration does not cover.
func TestUnitLabelsNeedTheLabelsCapability(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapLabels))
	spec := validSpec()
	spec.Units[0].Labels = map[string]string{"naoki.service": "web"}

	if _, err := b.Provision(context.Background(), spec); !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
		t.Fatalf("Provision = %v, want UNSUPPORTED", err)
	}
	if got := d.newCalls(); got != 0 {
		t.Errorf("the driver was called anyway (%d times)", got)
	}
}

// TestTheBridgeStampsItsOwnEcosystemLabel: the registry is in-process and the
// product is not — an environment is provisioned in one request and torn down in
// another. The stamp is how a later process finds what this one created, and it must
// carry the ref verbatim or it finds nothing.
func TestTheBridgeStampsItsOwnEcosystemLabel(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	got, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatal(err)
	}
	if v := d.bootedSpecs()[0].Labels[EcosystemLabel]; v != string(got.Ref) {
		t.Fatalf("%s = %q, want the ref %q", EcosystemLabel, v, got.Ref)
	}
}

// A caller cannot shadow it, because a caller that reused the key by accident would
// make the bridge unable to find its own units.
func TestTheEcosystemLabelCannotBeShadowed(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, allCapabilities())
	spec := validSpec()
	spec.Labels = map[string]string{EcosystemLabel: "someone-elses"}
	spec.Units[0].Labels = map[string]string{EcosystemLabel: "also-not-mine"}

	got, err := b.Provision(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if v := d.bootedSpecs()[0].Labels[EcosystemLabel]; v != string(got.Ref) {
		t.Fatalf("%s = %q, want the bridge's own ref %q", EcosystemLabel, v, got.Ref)
	}
}

// A driver with nowhere to put a label gets no stamp, and therefore cannot be found
// that way — which is why Destroy has a second route.
func TestNoStampWhenTheDriverHasNoLabels(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapLabels))
	if _, err := b.Provision(context.Background(), validSpec()); err != nil {
		t.Fatal(err)
	}
	if _, stamped := d.bootedSpecs()[0].Labels[EcosystemLabel]; stamped {
		t.Error("stamped a label on a driver that has nowhere to put one")
	}
}

// TestDestroyFindsAForgottenEcosystemByLabel is the cross-process case: the ref is
// not in the registry, the driver has labels and maintenance, so the bridge finds its
// own units and removes each. This is what docker needs — a ref there is a container
// id, and an ecosystem id matches nothing.
func TestDestroyFindsAForgottenEcosystemByLabel(t *testing.T) {
	d := &fakeDriver{listed: []pod.Listed{{ID: "ctr-1"}, {ID: "ctr-2"}}}
	b := newTestBridge(t, d, allCapabilities())

	if err := b.Destroy(context.Background(), "env-row-1"); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	_, lists, removes, prunes := d.operationCalls()
	if lists != 1 {
		t.Errorf("List calls = %d, want 1", lists)
	}
	if removes != 2 {
		t.Errorf("Remove calls = %d, want one per unit", removes)
	}
	if prunes != 1 {
		t.Error("the network was left behind; it outlives the last unit in it")
	}
}

// And without labels or maintenance the ref goes whole to the driver, which is what
// the remote protocol needs: its ref IS the project and deleting it is the ecosystem.
func TestDestroyDelegatesWholeWhenItCannotLookUp(t *testing.T) {
	d := &fakeDriver{}
	b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapMaintenance))

	if err := b.Destroy(context.Background(), "proj-1"); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	_, lists, removes, _ := d.operationCalls()
	if lists != 0 {
		t.Errorf("List calls = %d; this driver cannot list", lists)
	}
	if removes != 1 {
		t.Errorf("Remove calls = %d, want the ref delegated whole", removes)
	}
}

// --- DialAddress -------------------------------------------------------------

// TestDialAddressAsksTheDriverForTheUnitsOwnCoordinates pins the three values the
// legacy port needs. The ecosystem id is not decoration: docker derives the network
// name from it and resolves the in-network address on it, so sending the wrong one —
// or none, for a unit this bridge knows — is how the address comes back for a
// network nobody is on.
func TestDialAddressAsksTheDriverForTheUnitsOwnCoordinates(t *testing.T) {
	d := &fakeDriver{reachable: "127.0.0.1:34011"}
	b := newTestBridge(t, d, allCapabilities())

	got, err := b.Provision(context.Background(), validSpec())
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	unit := got.Units[0]

	addr, err := b.DialAddress(context.Background(), unit.Ref, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if addr != "127.0.0.1:34011" {
		t.Fatalf("addr = %q", addr)
	}
	asked := d.addressesAsked()
	want := fmt.Sprintf("%s|%s|3000", unit.Ref, got.Ref)
	if len(asked) == 0 || asked[len(asked)-1] != want {
		t.Fatalf("driver asked %v, want last %q", asked, want)
	}
}

// TestDialAddressFallsBackToTheDriverForAnUnknownRef: a ref this process did not
// issue is the ordinary case after a restart, and the ref is the driver's own id.
// Refusing it here would break exactly the request that outlived the process.
func TestDialAddressFallsBackToTheDriverForAnUnknownRef(t *testing.T) {
	d := &fakeDriver{reachable: "10.88.0.4:3000"}
	b := newTestBridge(t, d, allCapabilities())

	addr, err := b.DialAddress(context.Background(), "ctr-from-a-previous-life", 3000)
	if err != nil {
		t.Fatal(err)
	}
	if addr != "10.88.0.4:3000" {
		t.Fatalf("addr = %q", addr)
	}
	// With no record of the unit there is no ecosystem to name, and an invented one
	// would send docker looking on the wrong network. Empty is what the legacy port
	// already accepts.
	if asked := d.addressesAsked(); len(asked) != 1 || asked[0] != "ctr-from-a-previous-life||3000" {
		t.Fatalf("asked = %v", asked)
	}
}

func TestDialAddressRefusesWhatItCannotPromise(t *testing.T) {
	t.Run("undeclared capability never reaches the driver", func(t *testing.T) {
		d := &fakeDriver{reachable: "127.0.0.1:1"}
		b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapDialAddress))

		_, err := b.DialAddress(context.Background(), "ctr-1", 3000)
		if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
			t.Fatalf("err = %v, want UNSUPPORTED", err)
		}
		if asked := d.addressesAsked(); len(asked) != 0 {
			t.Fatalf("driver was asked anyway: %v", asked)
		}
	})

	t.Run("no ref and no port are invalid", func(t *testing.T) {
		d := &fakeDriver{reachable: "127.0.0.1:1"}
		b := newTestBridge(t, d, allCapabilities())

		if _, err := b.DialAddress(context.Background(), "  ", 3000); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
			t.Fatalf("empty ref: %v", err)
		}
		if _, err := b.DialAddress(context.Background(), "ctr-1", 0); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
			t.Fatalf("zero port: %v", err)
		}
		if asked := d.addressesAsked(); len(asked) != 0 {
			t.Fatalf("driver was asked anyway: %v", asked)
		}
	})

	t.Run("a driver failure keeps its code", func(t *testing.T) {
		d := &fakeDriver{reachableErr: pod.ErrPodNotFound}
		b := newTestBridge(t, d, allCapabilities())

		_, err := b.DialAddress(context.Background(), "ctr-1", 3000)
		if !ecosystem.IsCode(err, ecosystem.CodeNotFound) {
			t.Fatalf("err = %v, want NOT_FOUND", err)
		}
	})

	t.Run("an address with no host is not an address", func(t *testing.T) {
		// Measured behaviour of the port this wraps: every driver formats host:port,
		// and a bare port would make a proxy dial its own process.
		d := &fakeDriver{reachable: ":34011"}
		b := newTestBridge(t, d, allCapabilities())

		got, err := b.DialAddress(context.Background(), "ctr-1", 3000)
		if !ecosystem.IsCode(err, ecosystem.CodeInternal) {
			t.Fatalf("err = %v, want INTERNAL", err)
		}
		if got != "" {
			t.Fatalf("a refusal must carry no address, got %q", got)
		}
	})
}

// --- Exists ------------------------------------------------------------------

// withoutExistence is a driver that satisfies pod.Driver and nothing more. It is
// how a test builds the one pairing the bridge cannot fix: a declaration saying a
// capability is honoured over a driver that has no method for it.
type withoutExistence struct{ pod.Driver }

func TestExistsAnswersWhatTheDriverKnows(t *testing.T) {
	for _, answer := range []bool{true, false} {
		d := &fakeDriver{exists: answer}
		b := newTestBridge(t, d, allCapabilities())

		got, err := b.Exists(context.Background(), "env-1")
		if err != nil {
			t.Fatalf("Exists(%v): %v", answer, err)
		}
		if got != answer {
			t.Fatalf("Exists = %v, want %v", got, answer)
		}
		// The ref goes through as the driver's own id. A reconciler holds the row id
		// and nothing else, and the driver derives its coordinates from it.
		if asked := d.existenceAsked(); len(asked) != 1 || asked[0] != "env-1" {
			t.Fatalf("asked = %v", asked)
		}
	}
}

func TestExistsRefusesWhatItCannotPromise(t *testing.T) {
	t.Run("undeclared capability never reaches the driver", func(t *testing.T) {
		d := &fakeDriver{exists: true}
		b := newTestBridge(t, d, without(allCapabilities(), ecosystem.CapExistenceCheck))

		got, err := b.Exists(context.Background(), "env-1")
		if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
			t.Fatalf("err = %v, want UNSUPPORTED", err)
		}
		// And it must not answer false, which a reconciler reads as "tear it down".
		if got {
			t.Fatalf("got = %v", got)
		}
		if asked := d.existenceAsked(); len(asked) != 0 {
			t.Fatalf("driver was asked anyway: %v", asked)
		}
	})

	t.Run("no ref is invalid", func(t *testing.T) {
		d := &fakeDriver{exists: true}
		b := newTestBridge(t, d, allCapabilities())

		if _, err := b.Exists(context.Background(), "   "); !ecosystem.IsCode(err, ecosystem.CodeInvalid) {
			t.Fatalf("err = %v, want INVALID", err)
		}
		if asked := d.existenceAsked(); len(asked) != 0 {
			t.Fatalf("driver was asked anyway: %v", asked)
		}
	})

	t.Run("a driver failure is not an absence", func(t *testing.T) {
		// This is the distinction the reconciler is built on: a node that could not
		// be reached says nothing about whether the ecosystem is there, and reading
		// it as false destroys it.
		d := &fakeDriver{existsErr: pod.ErrDriverUnavailable}
		b := newTestBridge(t, d, allCapabilities())

		got, err := b.Exists(context.Background(), "env-1")
		if !ecosystem.IsCode(err, ecosystem.CodeUnavailable) {
			t.Fatalf("err = %v, want UNAVAILABLE", err)
		}
		if got {
			t.Fatalf("got = %v", got)
		}
	})

	t.Run("declared over a driver that cannot answer is internal, not gone", func(t *testing.T) {
		b, err := New(withoutExistence{&fakeDriver{}},
			ecosystem.Declaration{Driver: "fake", Capabilities: allCapabilities()},
			WithRefs(func() string { return "00000001" }))
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		got, existsErr := b.Exists(context.Background(), "env-1")
		if !ecosystem.IsCode(existsErr, ecosystem.CodeInternal) {
			t.Fatalf("err = %v, want INTERNAL", existsErr)
		}
		if got {
			t.Fatalf("got = %v", got)
		}
	})
}
