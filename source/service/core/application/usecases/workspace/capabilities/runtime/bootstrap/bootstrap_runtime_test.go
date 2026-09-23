package bootstrap

import (
	"context"
	"errors"
	"testing"

	"naokiagents/services/ecosystem"
)

// This file exists because it did not. The Execute path was rewritten from
// "create a live group and boot pods into it" to "provision atomically", and it
// shipped with a one-line test file — coverage borrowed from an adapter
// downstream, which is not coverage of this package.

// fake is a Provisioner whose every answer a test can replace, so each case is
// proven by one thing and not by a pile of them.
type fake struct {
	decl ecosystem.Declaration

	provisioned []ecosystem.Spec
	out         ecosystem.Provisioned
	provErr     error

	destroyed []ecosystem.EcosystemRef
	execs     []ecosystem.Command
	execOut   ecosystem.ExecResult
	execErr   error
}

func (f *fake) Declaration() ecosystem.Declaration { return f.decl }

func (f *fake) Provision(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	f.provisioned = append(f.provisioned, spec)
	return f.out, f.provErr
}

func (f *fake) Exec(_ context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	f.execs = append(f.execs, cmd)
	return f.execOut, f.execErr
}

func (f *fake) Destroy(_ context.Context, ref ecosystem.EcosystemRef) error {
	f.destroyed = append(f.destroyed, ref)
	return nil
}

// honest answers a provision the way a working driver does.
func honest(caps ...ecosystem.Capability) *fake {
	return &fake{
		decl: ecosystem.Declaration{Driver: "fake", Capabilities: caps},
		out: ecosystem.Provisioned{
			Ref:    "job-1",
			Status: ecosystem.StatusActive,
			Units: []ecosystem.ProvisionedUnit{{
				Name:   workspaceUnitName,
				Ref:    "runtime-1",
				Status: ecosystem.StatusActive,
			}},
		},
	}
}

func cmd() Command {
	return Command{
		Image:          "img:1",
		JobID:          "job-1",
		NetworkMode:    ecosystem.NetBridge,
		ResourceLimits: ecosystem.Limits{CPUMillis: 1000, MemoryMiB: 512},
		Labels:         map[string]string{"naoki.phase": "test"},
	}
}

func TestExecuteProvisionsOneUnitAndHandsBackItsRefs(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet, ecosystem.CapBootCommand, ecosystem.CapLabels)
	out, err := NewUseCase(f).Execute(context.Background(), cmd())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.provisioned) != 1 {
		t.Fatalf("provisioned %d times, want 1", len(f.provisioned))
	}
	spec := f.provisioned[0]
	if spec.Name != "job-1" {
		t.Errorf("Spec.Name = %q, want the JobID: it is what the product addresses the ecosystem by", spec.Name)
	}
	if len(spec.Units) != 1 || spec.Units[0].Name != workspaceUnitName {
		t.Fatalf("units = %+v, want exactly one named %q", spec.Units, workspaceUnitName)
	}
	if got := out.Session.PodRef(); got != "runtime-1" {
		t.Errorf("PodRef = %q, want the unit ref the driver issued", got)
	}
	if got := out.Session.PodKey(); got != workspaceUnitName {
		t.Errorf("PodKey = %q, want the unit name", got)
	}
}

// A capability the driver does not declare must not be asked for. Each row is a
// field that used to be dropped somewhere downstream in silence.
func TestExecuteAsksOnlyForWhatTheDriverDeclares(t *testing.T) {
	t.Run("boot command and working dir", func(t *testing.T) {
		with := honest(ecosystem.CapBridgeNet, ecosystem.CapBootCommand)
		if _, err := NewUseCase(with).Execute(context.Background(), cmd()); err != nil {
			t.Fatal(err)
		}
		u := with.provisioned[0].Units[0]
		if len(u.Command) == 0 {
			t.Error("a driver that declares boot-command was not given one")
		}
		if u.WorkingDir == "" {
			t.Error("a driver that declares boot-command was not given a working dir")
		}

		without := honest(ecosystem.CapBridgeNet)
		if _, err := NewUseCase(without).Execute(context.Background(), cmd()); err != nil {
			t.Fatal(err)
		}
		u = without.provisioned[0].Units[0]
		if len(u.Command) != 0 {
			t.Errorf("Command = %v; a driver that cannot honour it must not be asked", u.Command)
		}
		if u.WorkingDir != "" {
			t.Errorf("WorkingDir = %q; it travels with Command under one capability", u.WorkingDir)
		}
	})

	t.Run("labels", func(t *testing.T) {
		with := honest(ecosystem.CapBridgeNet, ecosystem.CapLabels)
		if _, err := NewUseCase(with).Execute(context.Background(), cmd()); err != nil {
			t.Fatal(err)
		}
		if len(with.provisioned[0].Labels) == 0 {
			t.Error("a driver that declares labels was not given any")
		}

		without := honest(ecosystem.CapBridgeNet)
		if _, err := NewUseCase(without).Execute(context.Background(), cmd()); err != nil {
			t.Fatal(err)
		}
		if len(without.provisioned[0].Labels) != 0 {
			t.Error("labels reached a driver with nowhere to put them")
		}
	})
}

// The one deliberate behaviour change in specFor: a driver that cannot serve a
// fraction of a CPU gets the next whole one, never less than was asked for.
func TestExecuteRoundsCPUUpRatherThanDownForAWholeCPUDriver(t *testing.T) {
	c := cmd()
	c.ResourceLimits.CPUMillis = 1500

	exact := honest(ecosystem.CapBridgeNet, ecosystem.CapFractionalCPU)
	if _, err := NewUseCase(exact).Execute(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := exact.provisioned[0].Units[0].Limits.CPUMillis; got != 1500 {
		t.Errorf("a driver that serves fractions got %dm, want the 1500m asked for", got)
	}

	whole := honest(ecosystem.CapBridgeNet)
	if _, err := NewUseCase(whole).Execute(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := whole.provisioned[0].Units[0].Limits.CPUMillis; got != 2000 {
		t.Errorf("got %dm, want 2000m — rounding down is the silent under-provision this replaced", got)
	}
}

// Provision is all-or-nothing, but a ref can come back on a failure the caller
// could not observe, and then it is the only handle to what may still be running.
func TestExecuteDestroysARefThatCameBackWithAnError(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet)
	f.provErr = errors.New("node lost the response")
	f.out = ecosystem.Provisioned{Ref: "job-1"}

	if _, err := NewUseCase(f).Execute(context.Background(), cmd()); err == nil {
		t.Fatal("Execute succeeded on a failed provision")
	}
	if len(f.destroyed) != 1 || f.destroyed[0] != "job-1" {
		t.Errorf("destroyed = %v, want the ref the failure carried — otherwise it leaks", f.destroyed)
	}
}

func TestExecuteDestroysNothingWhenTheFailureCarriesNoRef(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet)
	f.provErr = errors.New("refused before doing anything")
	// The zero value is the shape that matters: the contract says the ref is
	// empty when there is nothing to reconcile. Leaving the honest Provisioned in
	// place here was my own setup error, and it made this test pass for the wrong
	// reason on the first run — the fake returned a complete success alongside an
	// error, which no driver does.
	f.out = ecosystem.Provisioned{}

	if _, err := NewUseCase(f).Execute(context.Background(), cmd()); err == nil {
		t.Fatal("Execute succeeded on a failed provision")
	}
	if len(f.destroyed) != 0 {
		t.Errorf("destroyed = %v; there was nothing to reconcile", f.destroyed)
	}
}

// A success whose unit is missing is the empty success the contract refuses, and
// it must not leave the ecosystem behind either.
func TestExecuteRefusesASuccessWithoutTheUnitItAskedFor(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet)
	f.out.Units = nil

	if _, err := NewUseCase(f).Execute(context.Background(), cmd()); err == nil {
		t.Fatal("Execute accepted a provision with no unit in it")
	}
	if len(f.destroyed) != 1 {
		t.Errorf("destroyed = %v, want the half-built ecosystem torn down", f.destroyed)
	}
}

// Session.Pod hands out one method, bound to the unit ref, and is the single
// place a contract ExecResult becomes the port's Result.
func TestSessionPodExecsAgainstItsOwnUnit(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet)
	f.execOut = ecosystem.ExecResult{ExitCode: 3, Stdout: "out", Stderr: "err"}

	out, err := NewUseCase(f).Execute(context.Background(), cmd())
	if err != nil {
		t.Fatal(err)
	}
	res, err := out.Session.Pod().Exec(context.Background(), []string{"/bin/true"}, "/w")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 3 || res.Stdout != "out" || res.Stderr != "err" {
		t.Errorf("result = %+v, want the driver's answer carried across unchanged", res)
	}
	if len(f.execs) != 1 || f.execs[0].WorkDir != "/w" || len(f.execs[0].Argv) != 1 {
		t.Errorf("exec = %+v, want the argv and workdir the caller gave", f.execs)
	}
}

func TestSessionCloseDestroysOnceAndIsIdempotent(t *testing.T) {
	f := honest(ecosystem.CapBridgeNet)
	out, err := NewUseCase(f).Execute(context.Background(), cmd())
	if err != nil {
		t.Fatal(err)
	}
	if err := out.Session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Session.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if len(f.destroyed) != 1 {
		t.Errorf("destroyed %d times, want 1", len(f.destroyed))
	}
	if out.Session.Pod() != nil {
		t.Error("a closed session still hands out an executor")
	}
}

func TestExecuteRefusesAnEmptyImage(t *testing.T) {
	c := cmd()
	c.Image = "  "
	if _, err := NewUseCase(honest(ecosystem.CapBridgeNet)).Execute(context.Background(), c); err == nil {
		t.Fatal("Execute accepted a command with no image")
	}
}

func TestExecuteRefusesANilProvisioner(t *testing.T) {
	if _, err := NewUseCase(nil).Execute(context.Background(), cmd()); err == nil {
		t.Fatal("Execute accepted a nil provisioner")
	}
}
