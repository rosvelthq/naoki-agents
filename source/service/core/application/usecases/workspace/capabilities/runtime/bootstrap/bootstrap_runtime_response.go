package bootstrap

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/services/agentruntime/tools/unit"
	"naokiagents/services/ecosystem"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Session *Session
}

// Session is a running bootstrap environment (long-lived shim for Exec).
// Obtain via [UseCase.Execute]; release with [Session.Close].
//
// It holds refs rather than a live handle, which is the difference the contract
// makes: what this session owns is a name the service can resolve, not an object
// whose liveness only this process knows about.
type Session struct {
	provisioner    Provisioner
	ref            ecosystem.EcosystemRef
	unit           ecosystem.ProvisionedUnit
	execWorkingDir string
	stopGrace      time.Duration
}

// Pod is the booted workspace unit, as something a caller can run commands in.
//
// The name is kept from when this returned a six-method driver handle, because
// renaming it would touch every caller for no gain today; what changed is that
// it now hands out one method instead of six.
func (s *Session) Pod() unit.Executor {
	if s == nil || s.provisioner == nil || s.unit.Ref == "" {
		return nil
	}
	return boundUnit{provisioner: s.provisioner, ref: s.unit.Ref}
}

// PodRef is the opaque runtime id the product persists as ContainerRef. Prefer
// it over PodKey for anything provider-facing.
func (s *Session) PodRef() string {
	if s == nil {
		return ""
	}
	return string(s.unit.Ref)
}

// PodKey is the unit's name inside its ecosystem. It is not a runtime id; use
// PodRef for that.
func (s *Session) PodKey() string {
	if s == nil {
		return ""
	}
	return s.unit.Name
}

// ExecWorkingDir is cwd for posix_shell_steps (POSIX /bin/sh only).
func (s *Session) ExecWorkingDir() string {
	if s == nil {
		return ""
	}
	return s.execWorkingDir
}

// Close destroys the ecosystem and releases the session.
//
// It takes no context because its callers are deferred cleanups that have none
// left to give — the request context is usually already cancelled by the time a
// workspace is torn down, and teardown that gives up on a cancelled context is
// how a workspace leaks. So it makes its own, bounded by the stop grace.
func (s *Session) Close() error {
	if s == nil || s.provisioner == nil || s.ref == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout(s.stopGrace))
	defer cancel()
	err := s.provisioner.Destroy(ctx, s.ref)
	s.provisioner = nil
	s.ref = ""
	s.unit = ecosystem.ProvisionedUnit{}
	return err
}

// closeTimeout leaves room for a driver to stop a unit gracefully and then
// remove it, which is two operations, not one.
func closeTimeout(grace time.Duration) time.Duration {
	if grace <= 0 {
		grace = 5 * time.Second
	}
	return grace + 30*time.Second
}

// boundUnit binds one unit ref to the service, so a caller keeps holding a
// handle while the service holds the state.
//
// It is also the single place where a contract ExecResult becomes the port's
// Result. Keeping that conversion to one place is exactly what the type alias in
// application/unit was for.
type boundUnit struct {
	provisioner Provisioner
	ref         ecosystem.UnitRef
}

func (b boundUnit) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	res, err := b.provisioner.Exec(ctx, b.ref, ecosystem.Command{Argv: argv, WorkDir: workdir})
	if err != nil {
		return unit.Result{}, err
	}
	return res, nil
}
