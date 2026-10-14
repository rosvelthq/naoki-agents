package docker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/bridge"
)

// Adapter implements the ecosystem contract against the Docker daemon.
type Adapter struct {
	bridge   *bridge.Bridge
	provider *Provider
}

var (
	_ ecosystem.Ecosystem      = (*Adapter)(nil)
	_ ecosystem.RunsTools      = (*Adapter)(nil)
	_ ecosystem.OpensTerminals = (*Adapter)(nil)
	_ ecosystem.CopiesPaths    = (*Adapter)(nil)
	_ ecosystem.Maintains      = (*Adapter)(nil)
	_ ecosystem.Reaches        = (*Adapter)(nil)
	_ ecosystem.Reconciles     = (*Adapter)(nil)
)

// New dials Docker and returns an ecosystem adapter.
// ErrUnavailable is this host having no usable Docker daemon. It is a separate
// answer from "this adapter is misconfigured", and only the constructor can tell
// them apart: once both are an error value, a caller has to guess.
//
// The conformance harness is the caller that matters. "No docker here" must skip
// a subject, while a declaration the bridge rejects must fail the suite — and a
// harness that maps every error to "unavailable" turns a real defect into a green
// run, which is the failure this whole contract is built to remove.
var ErrUnavailable = errors.New("docker: no usable daemon on this host")

func New(ctx context.Context, cfg Config) (*Adapter, error) {
	provider, err := newProvider(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	adapted, err := bridge.New(provider, declaration, bridge.WithStableRefs())
	if err != nil {
		_ = provider.Close()
		return nil, err
	}
	return &Adapter{bridge: adapted, provider: provider}, nil
}

func (a *Adapter) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	return a.bridge.Provision(ctx, spec)
}

func (a *Adapter) Inspect(ctx context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
	return a.bridge.Inspect(ctx, ref)
}

func (a *Adapter) Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	return a.bridge.Exec(ctx, ref, cmd)
}

func (a *Adapter) Terminal(ctx context.Context, ref ecosystem.UnitRef, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	return a.bridge.Terminal(ctx, ref, opts)
}

func (a *Adapter) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	return a.bridge.Destroy(ctx, ref)
}

func (a *Adapter) Renew(ctx context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error {
	return a.bridge.Renew(ctx, ref, ttl)
}

func (a *Adapter) Declaration() ecosystem.Declaration {
	return a.bridge.Declaration()
}

func (a *Adapter) RunTool(ctx context.Context, ref ecosystem.UnitRef, name string, args []byte) (ecosystem.ToolResult, error) {
	return a.bridge.RunTool(ctx, ref, name, args)
}

func (a *Adapter) CopyPath(ctx context.Context, src, dst ecosystem.UnitRef, path string) error {
	return a.bridge.CopyPath(ctx, src, dst, path)
}

func (a *Adapter) List(ctx context.Context, selector map[string]string) ([]ecosystem.Listed, error) {
	return a.bridge.List(ctx, selector)
}

func (a *Adapter) Remove(ctx context.Context, ref ecosystem.UnitRef) error {
	return a.bridge.Remove(ctx, ref)
}

func (a *Adapter) PruneOrphanNets(ctx context.Context) error {
	return a.bridge.PruneOrphanNets(ctx)
}

func (a *Adapter) Exists(ctx context.Context, ref ecosystem.EcosystemRef) (bool, error) {
	return a.bridge.Exists(ctx, ref)
}

func (a *Adapter) DialAddress(ctx context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error) {
	return a.bridge.DialAddress(ctx, ref, unitPort)
}

// Close releases the Docker SDK client.
func (a *Adapter) Close() error {
	if a == nil || a.provider == nil {
		return nil
	}
	return a.provider.Close()
}
