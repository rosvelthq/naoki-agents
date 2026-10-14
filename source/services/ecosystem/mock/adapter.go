package mock

import (
	"context"
	"time"

	ecosystemcontract "naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/bridge"
)

type config struct {
	runtime *Runtime
}

// Option configures an in-memory ecosystem adapter.
type Option func(*config)

// WithRuntime uses rt as the adapter's execution backend.
func WithRuntime(rt *Runtime) Option {
	return func(cfg *config) {
		if rt != nil {
			cfg.runtime = rt
		}
	}
}

// Adapter implements the ecosystem contract in memory.
type Adapter struct {
	bridge   *bridge.Bridge
	provider *Provider
}

var (
	_ ecosystemcontract.Ecosystem      = (*Adapter)(nil)
	_ ecosystemcontract.RunsTools      = (*Adapter)(nil)
	_ ecosystemcontract.OpensTerminals = (*Adapter)(nil)
	_ ecosystemcontract.CopiesPaths    = (*Adapter)(nil)
	_ ecosystemcontract.Maintains      = (*Adapter)(nil)
	_ ecosystemcontract.Reaches        = (*Adapter)(nil)
	_ ecosystemcontract.Reconciles     = (*Adapter)(nil)
)

// New returns an in-memory ecosystem adapter.
func New(opts ...Option) (*Adapter, error) {
	cfg := config{runtime: &Runtime{}}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	provider := &Provider{rt: cfg.runtime}
	adapted, err := bridge.New(provider, declaration, bridge.WithStableRefs())
	if err != nil {
		return nil, err
	}
	return &Adapter{bridge: adapted, provider: provider}, nil
}

func (a *Adapter) Provision(ctx context.Context, spec ecosystemcontract.Spec) (ecosystemcontract.Provisioned, error) {
	return a.bridge.Provision(ctx, spec)
}

func (a *Adapter) Inspect(ctx context.Context, ref ecosystemcontract.EcosystemRef) (ecosystemcontract.Provisioned, error) {
	return a.bridge.Inspect(ctx, ref)
}

func (a *Adapter) Exec(ctx context.Context, ref ecosystemcontract.UnitRef, cmd ecosystemcontract.Command) (ecosystemcontract.ExecResult, error) {
	return a.bridge.Exec(ctx, ref, cmd)
}

func (a *Adapter) Terminal(ctx context.Context, ref ecosystemcontract.UnitRef, opts ecosystemcontract.TerminalOptions) (ecosystemcontract.TerminalSession, error) {
	return a.bridge.Terminal(ctx, ref, opts)
}

func (a *Adapter) Destroy(ctx context.Context, ref ecosystemcontract.EcosystemRef) error {
	return a.bridge.Destroy(ctx, ref)
}

func (a *Adapter) Renew(ctx context.Context, ref ecosystemcontract.EcosystemRef, ttl time.Duration) error {
	return a.bridge.Renew(ctx, ref, ttl)
}

func (a *Adapter) Declaration() ecosystemcontract.Declaration {
	return a.bridge.Declaration()
}

func (a *Adapter) RunTool(ctx context.Context, ref ecosystemcontract.UnitRef, name string, args []byte) (ecosystemcontract.ToolResult, error) {
	return a.bridge.RunTool(ctx, ref, name, args)
}

func (a *Adapter) CopyPath(ctx context.Context, src, dst ecosystemcontract.UnitRef, path string) error {
	return a.bridge.CopyPath(ctx, src, dst, path)
}

func (a *Adapter) List(ctx context.Context, selector map[string]string) ([]ecosystemcontract.Listed, error) {
	return a.bridge.List(ctx, selector)
}

func (a *Adapter) Remove(ctx context.Context, ref ecosystemcontract.UnitRef) error {
	return a.bridge.Remove(ctx, ref)
}

func (a *Adapter) PruneOrphanNets(ctx context.Context) error {
	return a.bridge.PruneOrphanNets(ctx)
}

func (a *Adapter) Exists(ctx context.Context, ref ecosystemcontract.EcosystemRef) (bool, error) {
	return a.bridge.Exists(ctx, ref)
}

func (a *Adapter) DialAddress(ctx context.Context, ref ecosystemcontract.UnitRef, unitPort uint16) (string, error) {
	return a.bridge.DialAddress(ctx, ref, unitPort)
}

// Close releases the in-memory provider.
func (a *Adapter) Close() error {
	if a == nil || a.provider == nil {
		return nil
	}
	return a.provider.Close()
}
