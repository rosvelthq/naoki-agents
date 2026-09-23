// Package conformance is the single suite every Ecosystems driver runs.
//
// Four drivers implement this contract and each one has its own tests, which
// means nothing about whether they are the same component. A suite that only
// the driver's own author reads is a second opinion from the same person.
//
// # Why this takes an interface instead of *testing.T
//
// A suite nobody can fail is decoration. To prove this one bites, a test has
// to run it against a driver that is deliberately wrong and assert that the
// suite reports it — which is impossible if the suite can only report through
// a *testing.T that would fail the test doing the proving. So the suite writes
// to TB, and Recorder captures what it wrote.
//
// # What the suite refuses to accept
//
// The failure this exists to catch is not a driver that errors. It is a driver
// that succeeds emptily: nil error, plausible zero value, nothing behind it.
// That is what makes a readiness signal lie, and a caller cannot tell it from
// a real success. Every scenario here checks the shape of a success as hard as
// it checks the shape of a failure.
//
// # What this suite does not prove yet, and why it matters where the gate lives
//
// The capability probes prove that an undeclared capability is refused. They do
// not prove that a declared one works — that needs a functional scenario per
// capability, and there is exactly one so far (CapBootCommand, added because its
// silent failure had already been measured in production code).
//
// There is a second, sharper limit worth knowing before reading a green run.
// Where the refusal is enforced decides what the probes measure. A driver that
// enforces its own declaration — remote.Driver does — is really being measured
// by them. A driver reached through an adapter that enforces the declaration on
// its behalf is not: the adapter answers the probe before the driver sees it, so
// the probes measure the adapter, once, for every driver behind it. That is a
// good property for the product and a trap for the reader of a test report.
//
// Concretely: dropping CapBootCommand from a bridged driver's declaration does
// not fail this suite. It makes the functional scenario skip, and the run gets
// faster and quieter. So the honest reading of a green run is "every absence is
// answered, and every capability that has a functional scenario works".
package conformance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"naokiagents/services/ecosystem"
)

// TB is the part of *testing.T this suite uses. It deliberately has no Fatalf:
// a scenario that cannot continue returns, and the rest still run, so one
// broken verb does not hide the state of the other five.
type TB interface {
	Helper()
	Errorf(format string, args ...any)
}

// Recorder is a TB that keeps what it was told instead of failing a test. It
// is how a test asserts that the suite caught something.
type Recorder struct {
	Failures []string
}

// Helper satisfies TB and does nothing: there is no stack to elide.
func (r *Recorder) Helper() {}

// Errorf records one failure.
func (r *Recorder) Errorf(format string, args ...any) {
	r.Failures = append(r.Failures, fmt.Sprintf(format, args...))
}

// Failed reports whether anything was recorded.
func (r *Recorder) Failed() bool { return len(r.Failures) > 0 }

// FailedWith reports whether any recorded failure mentions substr. Tests use
// it to assert *which* thing the suite caught, not merely that it caught one.
func (r *Recorder) FailedWith(substr string) bool {
	for _, f := range r.Failures {
		if strings.Contains(f, substr) {
			return true
		}
	}
	return false
}

// String renders every failure, one per line, for a test that wants to print
// what went wrong.
func (r *Recorder) String() string { return strings.Join(r.Failures, "\n") }

// Subject is what the suite needs to build and tear down a driver under test.
// A driver that cannot be constructed in the environment the suite runs in
// reports that by returning a nil Ecosystem from New, and the suite skips
// rather than inventing a pass.
type Subject struct {
	// Name identifies the driver in every failure message. A suite that cannot
	// say which driver failed produces a useless report.
	Name string

	// New builds the driver. Returning (nil, nil) means "not available here" —
	// no docker, no nknode — and the suite records nothing.
	New func(ctx context.Context) (ecosystem.Ecosystem, func(), error)

	// Image is a real image this driver can boot, and Argv a command that
	// exits 0 in it. Without them the behavioural scenarios cannot run.
	Image string
	Argv  []string
}

// Run executes every scenario the driver's own Declaration says applies. The
// declaration is the parameter, not a list kept in this file: a driver that
// grows a capability starts being held to it without anyone editing the suite.
func Run(ctx context.Context, t TB, s Subject) {
	t.Helper()

	if s.Name == "" {
		t.Errorf("subject has no name: a conformance failure that cannot name its driver is not actionable")
		return
	}
	if s.New == nil {
		t.Errorf("%s: subject has no New", s.Name)
		return
	}

	driver, cleanup, err := s.New(ctx)
	if err != nil {
		t.Errorf("%s: building the driver failed: %v", s.Name, err)
		return
	}
	if driver == nil {
		// Not available in this environment. Not a pass, not a failure.
		return
	}
	if cleanup != nil {
		defer cleanup()
	}

	decl := driver.Declaration()
	checkDeclaration(t, s.Name, decl)
	checkUnsupportedIsAnswered(ctx, t, s.Name, driver, decl)
	checkRefsAreRejectedNotGuessed(ctx, t, s.Name, driver)
	checkDestroyIsIdempotent(ctx, t, s.Name, driver)

	if s.Image == "" {
		// Everything below boots something. Without an image there is nothing
		// honest left to assert.
		return
	}
	checkProvisionIsNotEmptySuccess(ctx, t, s, driver, decl)
	checkDeclaredBootCommandRuns(ctx, t, s, driver, decl)
	checkDeclaredDialAddressAnswers(ctx, t, s, driver, decl)
	checkDeclaredExistenceCheckAnswers(ctx, t, s, driver, decl)
}

// checkDeclaration: a declaration that cannot name itself makes every other
// failure message useless, and a duplicate entry hides a typo.
func checkDeclaration(t TB, name string, d ecosystem.Declaration) {
	t.Helper()
	if strings.TrimSpace(d.Driver) == "" {
		t.Errorf("%s: Declaration.Driver is empty", name)
	}
	seen := make(map[ecosystem.Capability]bool, len(d.Capabilities))
	for _, c := range d.Capabilities {
		if strings.TrimSpace(string(c)) == "" {
			t.Errorf("%s: Declaration lists an empty capability", name)
			continue
		}
		if seen[c] {
			t.Errorf("%s: Declaration lists %q twice", name, c)
		}
		seen[c] = true
	}
}

// checkUnsupportedIsAnswered is the rule the whole Declaration exists for:
// what a driver does not declare, it must refuse by name. Dropping it silently
// is the failure this contract was written to remove.
func checkUnsupportedIsAnswered(
	ctx context.Context,
	t TB,
	name string,
	driver ecosystem.Ecosystem,
	d ecosystem.Declaration,
) {
	t.Helper()

	for _, probe := range undeclaredProbes(d) {
		spec := probe.spec()
		_, err := driver.Provision(ctx, spec)
		if err == nil {
			t.Errorf("%s: %s is not declared, but asking for it succeeded — "+
				"a capability that is silently dropped is worse than one that is missing",
				name, probe.capability)
			continue
		}
		if code := ecosystem.CodeOf(err); code != ecosystem.CodeUnsupported {
			t.Errorf("%s: %s is not declared; want UNSUPPORTED, got %s (%v)",
				name, probe.capability, codeName(code), err)
		}
	}
}

// checkRefsAreRejectedNotGuessed: a driver handed a ref it did not issue must
// say so. Guessing is how a stale row reaches somebody else's ecosystem.
func checkRefsAreRejectedNotGuessed(ctx context.Context, t TB, name string, driver ecosystem.Ecosystem) {
	t.Helper()

	_, err := driver.Inspect(ctx, "conformance-ref-that-was-never-issued")
	if err == nil {
		t.Errorf("%s: Inspect accepted a ref this driver never issued", name)
		return
	}
	if code := ecosystem.CodeOf(err); code != ecosystem.CodeNotFound && code != ecosystem.CodeInvalid {
		t.Errorf("%s: Inspect on an unknown ref: want NOT_FOUND or INVALID, got %s (%v)",
			name, codeName(code), err)
	}
}

// checkDestroyIsIdempotent: the contract says destroying what is already gone
// returns nil. A reconciler that has to distinguish "gone" from "error" on
// every sweep will eventually get it wrong.
func checkDestroyIsIdempotent(ctx context.Context, t TB, name string, driver ecosystem.Ecosystem) {
	t.Helper()

	if err := driver.Destroy(ctx, "conformance-ref-that-was-never-issued"); err != nil {
		t.Errorf("%s: Destroy on an unknown ref returned %v; the contract says it is idempotent", name, err)
	}
}

// checkProvisionIsNotEmptySuccess is the scenario this suite exists for. A
// driver that returns nil with a zero value passes every test its own author
// wrote, and lies to every caller.
func checkProvisionIsNotEmptySuccess(
	ctx context.Context,
	t TB,
	s Subject,
	driver ecosystem.Ecosystem,
	d ecosystem.Declaration,
) {
	t.Helper()

	spec := ecosystem.Spec{
		Name:  "conformance-" + sanitize(s.Name),
		Units: []ecosystem.Unit{{Name: "probe", Image: s.Image, Net: netFor(d)}},
	}

	got, err := driver.Provision(ctx, spec)
	if err != nil {
		if ecosystem.CodeOf(err) == "" {
			t.Errorf("%s: Provision failed with an unclassified error: %v — "+
				"a caller cannot branch on a message", s.Name, err)
			return
		}
		// A classified refusal is still a failure to boot. A Subject that
		// supplied an Image is asserting this driver can bring it up, and a
		// driver that cannot is either broken or pointed at a broken node.
		//
		// This used to return silently, on the reasoning that a refusal is a
		// legitimate answer. It is — for the capability probes above, which ask
		// for things on purpose. Here it meant the suite reported green against
		// a node that could not boot anything at all, in 0.34 seconds, which is
		// the exact failure mode the whole package exists to refuse.
		t.Errorf("%s: Provision of %q failed with %s: %v",
			s.Name, s.Image, codeName(ecosystem.CodeOf(err)), err)
		return
	}
	defer func() { _ = driver.Destroy(ctx, got.Ref) }()

	if got.Ref == "" {
		t.Errorf("%s: Provision returned no error and no ref — an ecosystem nobody can name "+
			"cannot be inspected or destroyed, so it leaks", s.Name)
	}
	if got.Status != ecosystem.StatusActive {
		t.Errorf("%s: Provision succeeded with status %q, want ACTIVE", s.Name, got.Status)
	}
	if len(got.Units) != len(spec.Units) {
		t.Errorf("%s: Provision succeeded with %d unit(s), spec asked for %d",
			s.Name, len(got.Units), len(spec.Units))
		return
	}
	for _, want := range spec.Units {
		unit, ok := got.Unit(want.Name)
		if !ok {
			t.Errorf("%s: Provision succeeded without the unit %q the spec asked for", s.Name, want.Name)
			continue
		}
		if unit.Ref == "" {
			t.Errorf("%s: unit %q came back with no ref, so nothing can be executed in it",
				s.Name, want.Name)
		}
		if unit.Status != ecosystem.StatusActive {
			t.Errorf("%s: unit %q came back with status %q inside a successful Provision",
				s.Name, want.Name, unit.Status)
		}
	}

	// Inspect must agree with what Provision just said. A driver whose readback
	// disagrees with its own answer is the shape of ENV-PREVIEW-BLANK.
	back, err := driver.Inspect(ctx, got.Ref)
	if err != nil {
		t.Errorf("%s: Inspect on a ref this driver just issued failed: %v", s.Name, err)
		return
	}
	if back.Ref != got.Ref {
		t.Errorf("%s: Inspect returned ref %q for %q", s.Name, back.Ref, got.Ref)
	}
	if len(back.Units) != len(got.Units) {
		t.Errorf("%s: Provision reported %d unit(s) and Inspect reports %d",
			s.Name, len(got.Units), len(back.Units))
	}
}

// bootMarkerPath is where the boot-command scenario leaves its mark. /tmp is
// the one directory every image the drivers boot is expected to have.
const (
	bootMarkerPath = "/tmp/naoki-conformance-boot"
	bootMarker     = "the-boot-command-ran"
)

// checkDeclaredBootCommandRuns is the other half of a declaration's promise.
// Every scenario above proves that an absence is refused, which is only half of
// "a declared capability must work": a capability nobody verifies is a claim,
// and the contract asks for more than a claim.
//
// CapBootCommand is verified first because it is the one whose silent failure
// was already measured. The remote protocol carries command and workingDir and
// nknode reads neither, so a driver on top of it reported a healthy unit
// running its image's own entrypoint. This scenario is what would have caught
// that without reading the node's source: boot a unit whose Command leaves a
// mark, then use the suite's other verb to read the mark back.
//
// A Subject that declares CapBootCommand is asserting its Image has a shell,
// which is the same kind of assertion Argv already makes.
func checkDeclaredBootCommandRuns(
	ctx context.Context,
	t TB,
	s Subject,
	driver ecosystem.Ecosystem,
	d ecosystem.Declaration,
) {
	t.Helper()
	if !d.Supports(ecosystem.CapBootCommand) {
		return
	}

	spec := ecosystem.Spec{
		Name: "conformance-boot-" + sanitize(s.Name),
		Units: []ecosystem.Unit{{
			Name:  "probe",
			Image: s.Image,
			Net:   netFor(d),
			Command: []string{"/bin/sh", "-c",
				"echo " + bootMarker + " > " + bootMarkerPath + " && sleep 300"},
		}},
	}

	got, err := driver.Provision(ctx, spec)
	if err != nil {
		t.Errorf("%s: declares %q, but a unit with a Command failed to boot: %v",
			s.Name, ecosystem.CapBootCommand, err)
		return
	}
	defer func() { _ = driver.Destroy(ctx, got.Ref) }()

	unit, ok := got.Unit("probe")
	if !ok || unit.Ref == "" {
		t.Errorf("%s: a unit booted with a Command came back without a ref", s.Name)
		return
	}

	res, err := driver.Exec(ctx, unit.Ref, ecosystem.Command{
		Argv:    []string{"/bin/sh", "-c", "cat " + bootMarkerPath},
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Errorf("%s: reading back what the boot command wrote failed: %v", s.Name, err)
		return
	}
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, bootMarker) {
		t.Errorf("%s: declares %q, but the Command it was given never ran: "+
			"%s is exit %d with stdout %q — the unit is up and running something else",
			s.Name, ecosystem.CapBootCommand, bootMarkerPath, res.ExitCode, res.Stdout)
	}
}

// checkDeclaredExistenceCheckAnswers verifies CapExistenceCheck the way the
// reconciler uses it: both answers, in the same run.
//
// The failure this catches is not an error. It is a driver that answers false for
// something that exists, or errors for something that does not. The caller of this
// method destroys what it is told is gone, so an answer that is merely plausible
// costs a running environment.
//
// The ref it asks about first is one it provisions here, and the second is one that
// was never issued. A driver that answers true to both is a stub; one that answers
// false to both forgot what it just created.
func checkDeclaredExistenceCheckAnswers(
	ctx context.Context,
	t TB,
	s Subject,
	driver ecosystem.Ecosystem,
	d ecosystem.Declaration,
) {
	t.Helper()
	if !d.Supports(ecosystem.CapExistenceCheck) {
		return
	}
	reconciler, ok := driver.(ecosystem.Reconciles)
	if !ok {
		t.Errorf("%s: declares %q but does not implement ecosystem.Reconciles",
			s.Name, ecosystem.CapExistenceCheck)
		return
	}

	// A ref nobody issued is the answer the reconciler acts on, and it must be an
	// answer rather than a failure: a driver that errors here stops every sweep.
	gone, err := reconciler.Exists(ctx, "conformance-ref-that-was-never-issued")
	if err != nil {
		t.Errorf("%s: Exists on a ref this driver never issued returned an error (%v); "+
			"the reconciler cannot tell that from \"I could not ask\" and does nothing",
			s.Name, err)
	} else if gone {
		t.Errorf("%s: Exists answered true for a ref this driver never issued", s.Name)
	}

	spec := ecosystem.Spec{
		Name:  "conformance-exists-" + sanitize(s.Name),
		Units: []ecosystem.Unit{{Name: "probe", Image: s.Image, Net: netFor(d)}},
	}
	got, provisionErr := driver.Provision(ctx, spec)
	if provisionErr != nil {
		t.Errorf("%s: declares %q, but provisioning something to ask about failed: %v",
			s.Name, ecosystem.CapExistenceCheck, provisionErr)
		return
	}
	defer func() { _ = driver.Destroy(ctx, got.Ref) }()

	here, err := reconciler.Exists(ctx, got.Ref)
	if err != nil {
		t.Errorf("%s: Exists on a ref this driver just issued returned an error: %v", s.Name, err)
		return
	}
	if !here {
		t.Errorf("%s: declares %q but answers false for the ecosystem it just created — "+
			"the reconciler reads that as gone and tears it down", s.Name, ecosystem.CapExistenceCheck)
	}

	// And after Destroy it must be gone. Answering true for what it has already
	// removed leaves a row nobody ever reclaims.
	if err := driver.Destroy(ctx, got.Ref); err != nil {
		t.Errorf("%s: Destroy of a ref it issued failed: %v", s.Name, err)
		return
	}
	if still, err := reconciler.Exists(ctx, got.Ref); err != nil {
		t.Errorf("%s: Exists after Destroy returned an error: %v", s.Name, err)
	} else if still {
		t.Errorf("%s: Exists still answers true after Destroy removed the ecosystem", s.Name)
	}
}

// dialPort is the port the dial scenario declares and listens on. 8080 rather
// than something exotic because a driver may only republish ports it expects to
// see, and this one every driver in the tree already handles.
const dialPort = 8080

// dialBanner is what the listener answers, so a successful connection can be
// told apart from a connection to something else that happens to be listening.
const dialBanner = "naoki-conformance-dial"

// checkDeclaredDialAddressAnswers verifies CapDialAddress the only way that
// means anything: get the address, then connect to it.
//
// A driver can format a plausible address without anything behind it — the mock
// answers 127.0.0.1 on whatever port it is asked about, which is why it does not
// declare this capability. Formatting is not reachability, the same way recording
// a boot command is not running one.
//
// The live half needs a process listening inside the unit, which needs the unit
// to stay up, which needs a Command. So a driver that does not declare
// CapBootCommand gets the structural half only: an address that parses, with a
// host in it, for a port the unit declared. That is stated rather than skipped
// silently, because "this driver was not fully verified here" is information.
func checkDeclaredDialAddressAnswers(
	ctx context.Context,
	t TB,
	s Subject,
	driver ecosystem.Ecosystem,
	d ecosystem.Declaration,
) {
	t.Helper()
	if !d.Supports(ecosystem.CapDialAddress) {
		return
	}
	reaches, ok := driver.(ecosystem.Reaches)
	if !ok {
		t.Errorf("%s: declares %q but does not implement ecosystem.Reaches", s.Name, ecosystem.CapDialAddress)
		return
	}

	unitSpec := ecosystem.Unit{
		Name:  "probe",
		Image: s.Image,
		Net:   netFor(d),
		Ports: []ecosystem.Port{{Port: dialPort}},
	}
	live := d.Supports(ecosystem.CapBootCommand)
	if live {
		// busybox nc, one connection at a time, restarted forever. The banner goes
		// out on connect so a reader gets it without sending anything first.
		unitSpec.Command = []string{"/bin/sh", "-c",
			"while true; do printf " + dialBanner + " | nc -l -p " + strconv.Itoa(dialPort) + "; done"}
	}

	spec := ecosystem.Spec{
		Name:  "conformance-dial-" + sanitize(s.Name),
		Units: []ecosystem.Unit{unitSpec},
	}
	got, err := driver.Provision(ctx, spec)
	if err != nil {
		t.Errorf("%s: declares %q, but a unit declaring one port failed to boot: %v",
			s.Name, ecosystem.CapDialAddress, err)
		return
	}
	defer func() { _ = driver.Destroy(ctx, got.Ref) }()

	unit, found := got.Unit("probe")
	if !found || unit.Ref == "" {
		t.Errorf("%s: a unit declaring a port came back without a ref", s.Name)
		return
	}

	addr, err := reaches.DialAddress(ctx, unit.Ref, dialPort)
	if err != nil {
		t.Errorf("%s: declares %q, but asking where port %d of a unit it just booted answers failed: %v",
			s.Name, ecosystem.CapDialAddress, dialPort, err)
		return
	}
	host, port, splitErr := net.SplitHostPort(addr)
	if splitErr != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		t.Errorf("%s: DialAddress returned %q, which is not a host and a port a caller can dial",
			s.Name, addr)
		return
	}

	// A port is required, and the contract says so with a code rather than by
	// answering the unit's address on port zero.
	if _, err := reaches.DialAddress(ctx, unit.Ref, 0); ecosystem.CodeOf(err) != ecosystem.CodeInvalid {
		t.Errorf("%s: DialAddress with no port: want INVALID, got %s (%v)",
			s.Name, codeName(ecosystem.CodeOf(err)), err)
	}

	if !live {
		return
	}
	if err := dialAndRead(ctx, addr); err != nil {
		t.Errorf("%s: declares %q and reported %q for port %d, but nothing answers there: %v — "+
			"an address that does not connect is the fictitious success this declaration exists to prevent",
			s.Name, ecosystem.CapDialAddress, addr, dialPort, err)
	}
}

// dialAndRead connects and reads the banner, retrying while the listener starts.
// A unit that has just booted is allowed a moment; a unit that never answers is
// the failure.
func dialAndRead(ctx context.Context, addr string) error {
	deadline := time.Now().Add(15 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			last = err
			time.Sleep(250 * time.Millisecond)
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, len(dialBanner))
		n, readErr := io.ReadFull(conn, buf)
		_ = conn.Close()
		if readErr != nil {
			last = readErr
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if string(buf[:n]) != dialBanner {
			return fmt.Errorf("something answered %q at %s, which is not the unit that was booted", buf[:n], addr)
		}
		return nil
	}
	if last == nil {
		last = errors.New("deadline reached with no attempt")
	}
	return last
}

// probe is one undeclared capability and a spec that asks for exactly it.
type probe struct {
	capability ecosystem.Capability
	spec       func() ecosystem.Spec
}

// undeclaredProbes builds one probe per capability the driver did not declare.
// Only capabilities expressible through a Spec are probed here; the ones that
// are whole optional interfaces (tools, copy-path, maintenance) are answered by
// the type system instead.
func undeclaredProbes(d ecosystem.Declaration) []probe {
	base := func(mutate func(*ecosystem.Spec)) func() ecosystem.Spec {
		return func() ecosystem.Spec {
			s := ecosystem.Spec{
				Name:  "conformance-probe",
				Units: []ecosystem.Unit{{Name: "probe", Image: "scratch", Net: netFor(d)}},
			}
			mutate(&s)
			return s
		}
	}

	all := []probe{
		{ecosystem.CapTTL, base(func(s *ecosystem.Spec) { s.TTL = 30 * time.Minute })},
		{ecosystem.CapLabels, base(func(s *ecosystem.Spec) { s.Labels = map[string]string{"k": "v"} })},
		// Per-unit labels ride the same capability, and a driver that gates the
		// ecosystem's and forgets the unit's has a silent drop nobody would find.
		{ecosystem.CapLabels, base(func(s *ecosystem.Spec) {
			s.Units[0].Labels = map[string]string{"naoki.service": "probe"}
		})},
		{ecosystem.CapAliases, base(func(s *ecosystem.Spec) { s.Units[0].Aliases = []string{"alias"} })},
		{ecosystem.CapBootCommand, base(func(s *ecosystem.Spec) {
			s.Units[0].Command = []string{"/bin/true"}
			s.Units[0].WorkingDir = "/workspace"
		})},
		{ecosystem.CapHostMounts, base(func(s *ecosystem.Spec) {
			s.Units[0].Mounts = []ecosystem.Mount{{HostPath: "/tmp", Path: "/mnt"}}
		})},
		{ecosystem.CapFixedPublishedPorts, base(func(s *ecosystem.Spec) {
			s.Units[0].Ports = []ecosystem.Port{{Port: 8080, PublishedPort: 34011}}
		})},
		{ecosystem.CapFractionalCPU, base(func(s *ecosystem.Spec) {
			s.Units[0].Limits = ecosystem.Limits{CPUMillis: 1500}
		})},
		{ecosystem.CapDiskLimit, base(func(s *ecosystem.Spec) {
			s.Units[0].Limits = ecosystem.Limits{DiskMiB: 20480}
		})},
		{ecosystem.CapNoNet, base(func(s *ecosystem.Spec) { s.Units[0].Net = ecosystem.NetNone })},
		{ecosystem.CapHostNet, base(func(s *ecosystem.Spec) { s.Units[0].Net = ecosystem.NetHost })},
	}

	out := make([]probe, 0, len(all))
	for _, p := range all {
		if !d.Supports(p.capability) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].capability < out[j].capability })
	return out
}

// netFor picks a network mode the driver actually declares, so a scenario about
// something else does not fail for the wrong reason.
func netFor(d ecosystem.Declaration) ecosystem.NetMode {
	switch {
	case d.Supports(ecosystem.CapBridgeNet):
		return ecosystem.NetBridge
	case d.Supports(ecosystem.CapNoNet):
		return ecosystem.NetNone
	case d.Supports(ecosystem.CapHostNet):
		return ecosystem.NetHost
	default:
		return ecosystem.NetBridge
	}
}

func codeName(c ecosystem.Code) string {
	if c == "" {
		return "no code"
	}
	return string(c)
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}
