package conformance

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

// fake is a driver whose every behaviour a test can replace one at a time, so
// each scenario is proven by exactly one defect and not by a pile of them.
type fake struct {
	decl ecosystem.Declaration

	provision func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error)
	inspect   func(context.Context, ecosystem.EcosystemRef) (ecosystem.Provisioned, error)
	destroy   func(context.Context, ecosystem.EcosystemRef) error
	exec      func(context.Context, ecosystem.UnitRef, ecosystem.Command) (ecosystem.ExecResult, error)

	live map[ecosystem.EcosystemRef]ecosystem.Provisioned
}

func (f *fake) Declaration() ecosystem.Declaration { return f.decl }

func (f *fake) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	return f.provision(ctx, spec)
}

func (f *fake) Inspect(ctx context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
	return f.inspect(ctx, ref)
}

func (f *fake) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	return f.destroy(ctx, ref)
}

func (f *fake) Renew(context.Context, ecosystem.EcosystemRef, time.Duration) error { return nil }

func (f *fake) Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	return f.exec(ctx, ref, cmd)
}

// honest builds a driver that does everything the contract asks. Every test
// below starts from this and breaks exactly one thing.
func honest() *fake {
	f := &fake{
		decl: ecosystem.Declaration{
			Driver:       "honest",
			Capabilities: []ecosystem.Capability{ecosystem.CapBridgeNet},
		},
		live: make(map[ecosystem.EcosystemRef]ecosystem.Provisioned),
	}

	f.provision = func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		if err := f.refuseUndeclared(spec); err != nil {
			return ecosystem.Provisioned{}, err
		}
		ref := ecosystem.EcosystemRef(spec.Name + "#1")
		out := ecosystem.Provisioned{Ref: ref, Status: ecosystem.StatusActive}
		for _, u := range spec.Units {
			out.Units = append(out.Units, ecosystem.ProvisionedUnit{
				Name:   u.Name,
				Ref:    ecosystem.UnitRef(string(ref) + ":" + u.Name),
				Status: ecosystem.StatusActive,
			})
		}
		f.live[ref] = out
		return out, nil
	}

	f.inspect = func(_ context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
		got, ok := f.live[ref]
		if !ok {
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeNotFound, "Inspect",
				"no ecosystem %q", string(ref))
		}
		return got, nil
	}

	f.destroy = func(_ context.Context, ref ecosystem.EcosystemRef) error {
		delete(f.live, ref)
		return nil
	}

	// An honest driver that ran the boot command can show what it wrote. The
	// fake has no filesystem, so it answers the one read the suite performs.
	f.exec = func(_ context.Context, _ ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
		for _, arg := range cmd.Argv {
			if strings.Contains(arg, bootMarkerPath) {
				return ecosystem.ExecResult{Stdout: bootMarker + "\n"}, nil
			}
		}
		return ecosystem.ExecResult{}, nil
	}
	return f
}

// bootCommandHonest is the honest driver with CapBootCommand declared, which is
// what turns the functional boot-command scenario on.
func bootCommandHonest() *fake {
	f := honest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapBootCommand)
	return f
}

// refuseUndeclared is what an honest driver does: answer UNSUPPORTED by name
// for anything it did not declare.
func (f *fake) refuseUndeclared(spec ecosystem.Spec) error {
	const op = "Provision"
	if spec.TTL != 0 {
		if err := f.decl.Require(ecosystem.CapTTL, op); err != nil {
			return err
		}
	}
	if len(spec.Labels) > 0 {
		if err := f.decl.Require(ecosystem.CapLabels, op); err != nil {
			return err
		}
	}
	for _, u := range spec.Units {
		if len(u.Aliases) > 0 {
			if err := f.decl.Require(ecosystem.CapAliases, op); err != nil {
				return err
			}
		}
		if len(u.Command) > 0 || strings.TrimSpace(u.WorkingDir) != "" {
			if err := f.decl.Require(ecosystem.CapBootCommand, op); err != nil {
				return err
			}
		}
		if len(u.Labels) > 0 {
			if err := f.decl.Require(ecosystem.CapLabels, op); err != nil {
				return err
			}
		}
		for _, m := range u.Mounts {
			if strings.TrimSpace(m.HostPath) != "" {
				if err := f.decl.Require(ecosystem.CapHostMounts, op); err != nil {
					return err
				}
			}
		}
		for _, p := range u.Ports {
			if p.PublishedPort != 0 {
				if err := f.decl.Require(ecosystem.CapFixedPublishedPorts, op); err != nil {
					return err
				}
			}
		}
		if u.Limits.CPUMillis != 0 && u.Limits.CPUMillis%1000 != 0 {
			if err := f.decl.Require(ecosystem.CapFractionalCPU, op); err != nil {
				return err
			}
		}
		if u.Limits.DiskMiB != 0 {
			if err := f.decl.Require(ecosystem.CapDiskLimit, op); err != nil {
				return err
			}
		}
		switch u.Net {
		case ecosystem.NetNone:
			if err := f.decl.Require(ecosystem.CapNoNet, op); err != nil {
				return err
			}
		case ecosystem.NetHost:
			if err := f.decl.Require(ecosystem.CapHostNet, op); err != nil {
				return err
			}
		case ecosystem.NetBridge:
			if err := f.decl.Require(ecosystem.CapBridgeNet, op); err != nil {
				return err
			}
		}
	}
	return nil
}

func subjectFor(f *fake) Subject {
	return Subject{
		Name:  "fake",
		Image: "scratch",
		Argv:  []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			return f, func() {}, nil
		},
	}
}

func runSuite(t *testing.T, f *fake) *Recorder {
	t.Helper()
	rec := &Recorder{}
	Run(context.Background(), rec, subjectFor(f))
	return rec
}

// TestSuite_PassesAnHonestDriver is the half of the proof everybody forgets. A
// suite that fails everything is exactly as useless as one that passes
// everything, and it is easier to write by accident.
func TestSuite_PassesAnHonestDriver(t *testing.T) {
	rec := runSuite(t, honest())
	if rec.Failed() {
		t.Fatalf("the suite failed a driver that honours the contract:\n%s", rec)
	}
}

// TestSuite_PassesADriverThatRunsTheBootCommand is the positive half: a driver
// that declares CapBootCommand and really runs the command must pass, or the
// scenario is just a way to fail everyone who declares it.
func TestSuite_PassesADriverThatRunsTheBootCommand(t *testing.T) {
	rec := runSuite(t, bootCommandHonest())
	if rec.Failed() {
		t.Fatalf("the suite failed a driver that runs the command it was given:\n%s", rec)
	}
}

// TestSuite_CatchesABootCommandThatWasDropped is the scenario that would have
// caught the nknode defect from outside: the protocol carries command, the node
// reads it nowhere, so the unit comes up healthy running its image's own
// entrypoint and the mark the command was supposed to leave is not there.
func TestSuite_CatchesABootCommandThatWasDropped(t *testing.T) {
	f := bootCommandHonest()
	f.exec = func(context.Context, ecosystem.UnitRef, ecosystem.Command) (ecosystem.ExecResult, error) {
		// The unit is up. It just never ran what it was told to run, so the
		// file the command would have written does not exist.
		return ecosystem.ExecResult{ExitCode: 1, Stderr: "cat: can't open: No such file or directory"}, nil
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("never ran") {
		t.Fatalf("a driver that dropped the boot command reported green:\n%s", rec)
	}
}

// TestSuite_CatchesEmptySuccess is the defect this suite exists for: nil error
// and a plausible zero. It is what makes a readiness signal lie, and no test
// written by the driver's own author has ever caught it.
func TestSuite_CatchesEmptySuccess(t *testing.T) {
	f := honest()
	f.provision = func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
		return ecosystem.Provisioned{}, nil // "it worked"
	}

	rec := runSuite(t, f)
	if !rec.Failed() {
		t.Fatal("the suite accepted a Provision that returned nothing and called it success")
	}
	if !rec.FailedWith("no ref") {
		t.Errorf("the suite caught something, but not the missing ref:\n%s", rec)
	}
}

// TestSuite_CatchesADriverThatCannotBootAtAll closes a hole the suite shipped
// with. A classified refusal on the happy path used to return silently, so a
// driver pointed at a node that could boot nothing produced a green run in a
// third of a second. A Subject that supplies an Image is asserting the driver
// can bring it up; failing to is a failure, whatever code it carries.
func TestSuite_CatchesADriverThatCannotBootAtAll(t *testing.T) {
	f := honest()
	f.provision = func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
		// Exactly what the live node answers when its kernel script is missing:
		// a classified failure, and nothing boots.
		return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, "Provision",
			"kernel: ensure-kernel.sh: no such file or directory")
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("failed with INTERNAL") {
		t.Fatalf("a driver that cannot boot anything reported green:\n%s", rec)
	}
}

// TestSuite_CatchesAUnitThatIsNotThere: the ecosystem comes back named and
// ACTIVE, but the unit the caller asked for is missing. Everything a shallow
// check looks at is fine.
func TestSuite_CatchesAUnitThatIsNotThere(t *testing.T) {
	f := honest()
	inner := f.provision
	f.provision = func(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		got, err := inner(ctx, spec)
		if err != nil {
			return got, err
		}
		got.Units = nil
		return got, nil
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("unit") {
		t.Fatalf("a successful Provision with no units went unnoticed:\n%s", rec)
	}
}

// TestSuite_CatchesAUnitWithNoRef: the unit is listed and ACTIVE but carries no
// ref, so nothing can ever be executed in it.
func TestSuite_CatchesAUnitWithNoRef(t *testing.T) {
	f := honest()
	inner := f.provision
	f.provision = func(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		got, err := inner(ctx, spec)
		if err != nil {
			return got, err
		}
		for i := range got.Units {
			got.Units[i].Ref = ""
		}
		return got, nil
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("no ref") {
		t.Fatalf("a unit with no ref went unnoticed:\n%s", rec)
	}
}

// TestSuite_CatchesASilentlyDroppedCapability is the rule the Declaration
// exists for. The driver does not declare TTL and accepts it anyway: the
// caller believes it has an expiry it does not have.
func TestSuite_CatchesASilentlyDroppedCapability(t *testing.T) {
	f := honest()
	f.provision = func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		// Ignores the declaration entirely and takes whatever it is given.
		ref := ecosystem.EcosystemRef(spec.Name + "#1")
		out := ecosystem.Provisioned{Ref: ref, Status: ecosystem.StatusActive}
		for _, u := range spec.Units {
			out.Units = append(out.Units, ecosystem.ProvisionedUnit{
				Name:   u.Name,
				Ref:    ecosystem.UnitRef(string(ref) + ":" + u.Name),
				Status: ecosystem.StatusActive,
			})
		}
		f.live[ref] = out
		return out, nil
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("silently dropped") {
		t.Fatalf("an undeclared capability was accepted and nobody noticed:\n%s", rec)
	}
}

// TestSuite_CatchesTheWrongCodeForAnUndeclaredCapability: refusing is not
// enough; the refusal has to be one a caller can branch on.
func TestSuite_CatchesTheWrongCodeForAnUndeclaredCapability(t *testing.T) {
	f := honest()
	f.provision = func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		if spec.TTL != 0 {
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, "Provision", "nope")
		}
		return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeUnsupported, "Provision", "nope")
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("want UNSUPPORTED, got INTERNAL") {
		t.Fatalf("a refusal with the wrong code went unnoticed:\n%s", rec)
	}
}

// TestSuite_CatchesAGuessedRef: handed a ref it never issued, the driver
// answers as if it knew it. That is how a stale row reaches a replacement.
func TestSuite_CatchesAGuessedRef(t *testing.T) {
	f := honest()
	f.inspect = func(_ context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
		return ecosystem.Provisioned{Ref: ref, Status: ecosystem.StatusActive}, nil
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("never issued") {
		t.Fatalf("a driver that accepts any ref went unnoticed:\n%s", rec)
	}
}

// TestSuite_CatchesANonIdempotentDestroy.
func TestSuite_CatchesANonIdempotentDestroy(t *testing.T) {
	f := honest()
	f.destroy = func(context.Context, ecosystem.EcosystemRef) error {
		return ecosystem.Errorf(ecosystem.CodeNotFound, "Destroy", "no such ecosystem")
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("idempotent") {
		t.Fatalf("a Destroy that errors on something already gone went unnoticed:\n%s", rec)
	}
}

// TestSuite_CatchesAnUnclassifiedError: a driver may refuse, but a message
// alone gives a caller nothing to branch on.
func TestSuite_CatchesAnUnclassifiedError(t *testing.T) {
	f := honest()
	f.provision = func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		if spec.TTL != 0 || len(spec.Labels) > 0 {
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeUnsupported, "Provision", "nope")
		}
		return ecosystem.Provisioned{}, errString("something went wrong")
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("unclassified") {
		t.Fatalf("an error with no code went unnoticed:\n%s", rec)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// TestSuite_CatchesAnAnonymousDeclaration: step 03's whole output is a report
// saying which driver failed what. A declaration that cannot name itself makes
// that report useless.
func TestSuite_CatchesAnAnonymousDeclaration(t *testing.T) {
	f := honest()
	f.decl.Driver = ""

	rec := runSuite(t, f)
	if !rec.FailedWith("Declaration.Driver is empty") {
		t.Fatalf("an anonymous driver went unnoticed:\n%s", rec)
	}
}

func TestSuite_CatchesADuplicateCapability(t *testing.T) {
	f := honest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapBridgeNet)

	rec := runSuite(t, f)
	if !rec.FailedWith("twice") {
		t.Fatalf("a duplicated capability went unnoticed:\n%s", rec)
	}
}

// TestSuite_NamesTheDriverInEveryFailure: a conformance run across four
// drivers produces one list, and a line that does not say whose it is costs
// more than it reports.
func TestSuite_NamesTheDriverInEveryFailure(t *testing.T) {
	f := honest()
	f.provision = func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
		return ecosystem.Provisioned{}, nil
	}

	rec := runSuite(t, f)
	if !rec.Failed() {
		t.Fatal("expected failures")
	}
	for _, line := range rec.Failures {
		if !strings.HasPrefix(line, "fake:") {
			t.Errorf("failure does not name its driver: %q", line)
		}
	}
}

// TestSuite_SkipsADriverThatIsNotAvailableHere: no docker, no nknode. Not a
// pass and not a failure — inventing either is how a suite starts lying.
func TestSuite_SkipsADriverThatIsNotAvailableHere(t *testing.T) {
	rec := &Recorder{}
	Run(context.Background(), rec, Subject{
		Name:  "absent",
		Image: "scratch",
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			return nil, nil, nil
		},
	})
	if rec.Failed() {
		t.Fatalf("an unavailable driver was reported as failing:\n%s", rec)
	}
}

// TestSuite_ProbesOnlyWhatIsUndeclared: a driver that declares a capability is
// not asked to refuse it.
func TestSuite_ProbesOnlyWhatIsUndeclared(t *testing.T) {
	d := ecosystem.Declaration{
		Driver: "x",
		Capabilities: []ecosystem.Capability{
			ecosystem.CapBridgeNet, ecosystem.CapTTL, ecosystem.CapLabels,
		},
	}
	for _, p := range undeclaredProbes(d) {
		if d.Supports(p.capability) {
			t.Errorf("probing %q, which the driver declares", p.capability)
		}
	}
	// And it does probe the ones that are missing.
	var sawDisk bool
	for _, p := range undeclaredProbes(d) {
		if p.capability == ecosystem.CapDiskLimit {
			sawDisk = true
		}
	}
	if !sawDisk {
		t.Error("CapDiskLimit is undeclared and was not probed")
	}
}

// TestSuite_ProbeSpecsAskForExactlyTheirCapability guards the suite against
// itself: a probe whose spec asks for two things at once would blame the wrong
// capability when a driver refuses.
func TestSuite_ProbeSpecsAskForExactlyTheirCapability(t *testing.T) {
	empty := ecosystem.Declaration{Driver: "none"}
	for _, p := range undeclaredProbes(empty) {
		spec := p.spec()
		honestDriver := honest()
		honestDriver.decl = ecosystem.Declaration{
			Driver:       "all-but-one",
			Capabilities: allCapabilitiesExcept(p.capability),
		}
		_, err := honestDriver.Provision(context.Background(), spec)
		if !ecosystem.IsCode(err, ecosystem.CodeUnsupported) {
			t.Errorf("probe for %q: a driver missing only that capability answered %v",
				p.capability, err)
		}
	}
}

func allCapabilitiesExcept(skip ecosystem.Capability) []ecosystem.Capability {
	all := []ecosystem.Capability{
		ecosystem.CapNoNet, ecosystem.CapTTL, ecosystem.CapBridgeNet, ecosystem.CapHostNet,
		ecosystem.CapAliases, ecosystem.CapHostMounts, ecosystem.CapPublishedPorts,
		ecosystem.CapFixedPublishedPorts, ecosystem.CapLabels, ecosystem.CapDiskLimit,
		ecosystem.CapFractionalCPU, ecosystem.CapIncarnationRefs, ecosystem.CapMaintenance,
		ecosystem.CapTools, ecosystem.CapTerminal, ecosystem.CapCopyPath, ecosystem.CapBootCommand,
	}
	out := make([]ecosystem.Capability, 0, len(all))
	for _, c := range all {
		if c != skip {
			out = append(out, c)
		}
	}
	return out
}

// TestRecorder_KeepsOrderAndText is small but load-bearing: every assertion
// above depends on FailedWith seeing what Errorf was given.
func TestRecorder_KeepsOrderAndText(t *testing.T) {
	rec := &Recorder{}
	rec.Errorf("first %d", 1)
	rec.Errorf("second %s", "two")
	if len(rec.Failures) != 2 || rec.Failures[0] != "first 1" || rec.Failures[1] != "second two" {
		t.Fatalf("got %#v", rec.Failures)
	}
	if !rec.FailedWith("second") || rec.FailedWith("third") {
		t.Fatal("FailedWith does not match what it was given")
	}
	if got := rec.String(); got != "first 1\nsecond two" {
		t.Fatalf("String() = %q", got)
	}
}

// TestSuite_CatchesADriverThatGatesOnlyHalfOfACapability is what the per-unit
// label probe is for. A driver can gate Spec.Labels, forget Unit.Labels, and look
// completely correct: it declares nothing about labels and refuses the obvious
// spelling. The suite has to ask both ways or the half it does not ask about is a
// silent drop.
func TestSuite_CatchesADriverThatGatesOnlyHalfOfACapability(t *testing.T) {
	f := honest()
	inner := f.provision
	f.provision = func(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
		// Gate the ecosystem's labels, accept the unit's. A plausible oversight.
		for _, u := range spec.Units {
			u.Labels = nil
		}
		return inner(ctx, stripUnitLabels(spec))
	}

	rec := runSuite(t, f)
	if !rec.FailedWith("labels") {
		t.Fatalf("a driver that gates only Spec.Labels reported green:\n%s", rec)
	}
}

// stripUnitLabels is the oversight itself: the unit's labels are dropped on the
// floor and the spec is accepted.
func stripUnitLabels(spec ecosystem.Spec) ecosystem.Spec {
	out := spec
	out.Units = make([]ecosystem.Unit, len(spec.Units))
	for i, u := range spec.Units {
		u.Labels = nil
		out.Units[i] = u
	}
	return out
}

// --- CapDialAddress ----------------------------------------------------------

// reaching is the honest driver plus the dial capability. It is a separate type,
// like the driver under test would be: declaring a capability and not
// implementing its interface is one of the things the suite has to catch, and a
// fake that always implements it could not prove that.
type reaching struct {
	*fake
	addr     string
	dialCall int
}

func (r *reaching) DialAddress(_ context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error) {
	r.dialCall++
	if unitPort == 0 {
		return "", ecosystem.Errorf(ecosystem.CodeInvalid, "DialAddress", "unit port is required")
	}
	if strings.TrimSpace(string(ref)) == "" {
		return "", ecosystem.Errorf(ecosystem.CodeInvalid, "DialAddress", "unit ref is required")
	}
	return r.addr, nil
}

// listener stands a real TCP server up that answers the banner, which is what
// lets the self-test prove the live half of the scenario without docker.
func listener(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte(dialBanner))
			_ = conn.Close()
		}
	}()
	return ln.Addr().String()
}

func dialHonest(t *testing.T, addr string) *reaching {
	t.Helper()
	f := bootCommandHonest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapDialAddress, ecosystem.CapFixedPublishedPorts)
	return &reaching{fake: f, addr: addr}
}

func runSuiteOn(t *testing.T, driver ecosystem.Ecosystem) *Recorder {
	t.Helper()
	rec := &Recorder{}
	Run(context.Background(), rec, Subject{
		Name:  "fake",
		Image: "scratch",
		Argv:  []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) {
			return driver, func() {}, nil
		},
	})
	return rec
}

func TestSuite_PassesADriverWhoseAddressAnswers(t *testing.T) {
	d := dialHonest(t, listener(t))
	rec := runSuiteOn(t, d)
	if rec.Failed() {
		t.Fatalf("honest reachable driver reported failures:\n%s", rec)
	}
	if d.dialCall == 0 {
		t.Fatal("the scenario never asked for an address")
	}
}

// TestSuite_CatchesAnAddressWithNothingBehindIt is the whole point of the
// scenario. A well-formed address is the cheapest possible lie: the mock driver
// produces one for free, which is why it does not declare the capability.
func TestSuite_CatchesAnAddressWithNothingBehindIt(t *testing.T) {
	// A unit that just booted is allowed a moment to start listening, so the
	// scenario retries until its deadline. Here nothing will ever answer, and the
	// context is what bounds that: the suite takes one, and this is the test that
	// proves it is honoured rather than slept through.
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	// Port 1 on loopback: syntactically perfect, nothing listening.
	rec := &Recorder{}
	d := dialHonest(t, "127.0.0.1:1")
	Run(ctx, rec, Subject{
		Name: "fake", Image: "scratch", Argv: []string{"/bin/true"},
		New: func(context.Context) (ecosystem.Ecosystem, func(), error) { return d, func() {}, nil },
	})
	if !rec.FailedWith("nothing answers there") {
		t.Fatalf("suite accepted a dead address:\n%s", rec)
	}
}

func TestSuite_CatchesSomethingElseAnsweringAtTheAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte("some other service entirely"))
			_ = conn.Close()
		}
	}()

	rec := runSuiteOn(t, dialHonest(t, ln.Addr().String()))
	if !rec.FailedWith("not the unit that was booted") {
		t.Fatalf("suite accepted an answer from something else:\n%s", rec)
	}
}

func TestSuite_CatchesADeclaredDialAddressWithNoImplementation(t *testing.T) {
	f := bootCommandHonest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapDialAddress)

	rec := runSuiteOn(t, f)
	if !rec.FailedWith("does not implement ecosystem.Reaches") {
		t.Fatalf("suite accepted a capability with no interface behind it:\n%s", rec)
	}
}

// TestSuite_CatchesAnAddressForNoPort: answering an address when no port was
// named means the caller gets somewhere to dial for a question it did not ask.
func TestSuite_CatchesAnAddressForNoPort(t *testing.T) {
	d := &lenientReaching{reaching: dialHonest(t, listener(t))}
	rec := runSuiteOn(t, d)
	if !rec.FailedWith("want INVALID") {
		t.Fatalf("suite accepted an address for port zero:\n%s", rec)
	}
}

type lenientReaching struct{ *reaching }

func (l *lenientReaching) DialAddress(_ context.Context, _ ecosystem.UnitRef, _ uint16) (string, error) {
	return l.addr, nil
}

// TestSuite_DoesNotDialADriverThatDoesNotDeclareIt: the suite reads the
// declaration, not the type. A driver that implements Reaches without declaring
// it is not held to it — the declaration is the promise.
func TestSuite_DoesNotDialADriverThatDoesNotDeclareIt(t *testing.T) {
	d := &reaching{fake: bootCommandHonest(), addr: "127.0.0.1:1"}
	rec := runSuiteOn(t, d)
	if rec.Failed() {
		t.Fatalf("suite held an undeclared capability against the driver:\n%s", rec)
	}
	if d.dialCall != 0 {
		t.Fatalf("suite dialled a driver that never declared it (%d calls)", d.dialCall)
	}
}

// --- CapExistenceCheck -------------------------------------------------------

// reconciling is the honest driver plus the existence check, answering from the
// same map Provision and Destroy write. Separate type for the same reason as
// reaching: declaring a capability without implementing its interface is one of
// the things the suite has to catch.
type reconciling struct {
	*fake
	answer func(ecosystem.EcosystemRef) (bool, error)
	calls  int
}

func (r *reconciling) Exists(_ context.Context, ref ecosystem.EcosystemRef) (bool, error) {
	r.calls++
	if r.answer != nil {
		return r.answer(ref)
	}
	_, ok := r.live[ref]
	return ok, nil
}

func existenceHonest() *reconciling {
	f := honest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapExistenceCheck)
	return &reconciling{fake: f}
}

func TestSuite_PassesADriverThatKnowsWhatItHas(t *testing.T) {
	d := existenceHonest()
	rec := runSuiteOn(t, d)
	if rec.Failed() {
		t.Fatalf("honest reconciling driver reported failures:\n%s", rec)
	}
	if d.calls == 0 {
		t.Fatal("the scenario never asked")
	}
}

// TestSuite_CatchesADriverThatForgotWhatItCreated is the docker-over-a-restart
// shape: an in-process registry answers false for everything it did not create
// itself. The reconciler reads that as gone and destroys live infrastructure.
func TestSuite_CatchesADriverThatForgotWhatItCreated(t *testing.T) {
	d := existenceHonest()
	d.answer = func(ecosystem.EcosystemRef) (bool, error) { return false, nil }

	rec := runSuiteOn(t, d)
	if !rec.FailedWith("answers false for the ecosystem it just created") {
		t.Fatalf("suite accepted a driver with amnesia:\n%s", rec)
	}
}

func TestSuite_CatchesADriverThatClaimsEverythingExists(t *testing.T) {
	d := existenceHonest()
	d.answer = func(ecosystem.EcosystemRef) (bool, error) { return true, nil }

	rec := runSuiteOn(t, d)
	if !rec.FailedWith("never issued") {
		t.Fatalf("suite accepted a driver that says yes to everything:\n%s", rec)
	}
}

// TestSuite_CatchesAnExistenceCheckThatErrorsOnAMissingRef: "gone" has to be an
// answer. A driver that errors instead stops every sweep, and a reconciler that
// cannot distinguish that from a transport failure correctly does nothing —
// forever.
func TestSuite_CatchesAnExistenceCheckThatErrorsOnAMissingRef(t *testing.T) {
	d := existenceHonest()
	d.answer = func(ref ecosystem.EcosystemRef) (bool, error) {
		if _, ok := d.live[ref]; ok {
			return true, nil
		}
		return false, ecosystem.Errorf(ecosystem.CodeNotFound, "Exists", "no ecosystem %q", string(ref))
	}

	rec := runSuiteOn(t, d)
	if !rec.FailedWith("returned an error") {
		t.Fatalf("suite accepted an error where an answer belongs:\n%s", rec)
	}
}

// TestSuite_CatchesAnExistenceCheckThatSurvivesDestroy: a driver still answering
// true for what it removed leaves a row nobody reclaims.
func TestSuite_CatchesAnExistenceCheckThatSurvivesDestroy(t *testing.T) {
	d := existenceHonest()
	var created ecosystem.EcosystemRef
	d.answer = func(ref ecosystem.EcosystemRef) (bool, error) {
		if _, ok := d.live[ref]; ok {
			created = ref
			return true, nil
		}
		return ref == created, nil
	}

	rec := runSuiteOn(t, d)
	if !rec.FailedWith("still answers true after Destroy") {
		t.Fatalf("suite accepted a driver that never forgets:\n%s", rec)
	}
}

func TestSuite_CatchesADeclaredExistenceCheckWithNoImplementation(t *testing.T) {
	f := honest()
	f.decl.Capabilities = append(f.decl.Capabilities, ecosystem.CapExistenceCheck)

	rec := runSuiteOn(t, f)
	if !rec.FailedWith("does not implement ecosystem.Reconciles") {
		t.Fatalf("suite accepted a capability with no interface behind it:\n%s", rec)
	}
}

func TestSuite_DoesNotAskADriverThatDoesNotDeclareTheExistenceCheck(t *testing.T) {
	d := &reconciling{fake: honest()}
	rec := runSuiteOn(t, d)
	if rec.Failed() {
		t.Fatalf("suite held an undeclared capability against the driver:\n%s", rec)
	}
	if d.calls != 0 {
		t.Fatalf("suite asked a driver that never declared it (%d calls)", d.calls)
	}
}
