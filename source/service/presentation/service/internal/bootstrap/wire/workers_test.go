package wire

import (
	"context"
	"testing"

	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func TestWireWorkers_MinimalConfigDoesNotPanic(t *testing.T) {
	deps := &dependencies.Dependencies{
		Config: config.Config{
			Jobs: config.JobsConfig{Enabled: false},
		},
		App: composition.NewApp(),
	}
	s := &state{}

	if err := WireWorkers(deps.Config, deps, s, context.Background()); err != nil {
		t.Fatal(err)
	}

	if deps.Infra.WorkerPool == nil {
		t.Fatal("expected worker pool")
	}
}

type stubVCSRegistry struct{}

func (stubVCSRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return nil, nil
}

// RegisterWorkerUseCases returns early unless it sees both a VCS registry and an
// Ecosystem, and everything it registers — the image-build use case among them — dies
// with that return. The Ecosystem it reads must therefore be the one this literal
// sets.
//
// It was not: WorkerRegisterDeps declared its own Ecosystem field, shadowing the
// embedded RegisterDeps.Ecosystem, and no construction site ever set the shadow.
// The guard read nil in every deployment, so SmokeResolve failed at boot on
// workspace.Service. The whole unit battery stayed green because nothing but a
// real boot resolves the graph; only e2e caught it, and e2e had never been run.
func TestWireWorkers_EcosystemReachesWorkerRegistration(t *testing.T) {
	eco, err := buildEcosystem(config.EnvironmentsConfig{ProviderMode: "mock"}, "", "localhost")
	if err != nil {
		t.Fatal(err)
	}

	deps := &dependencies.Dependencies{
		Config: config.Config{
			Jobs: config.JobsConfig{Enabled: false},
			// A non-nil Ecosystem also wires the environments proxy, which
			// refuses to build without a session secret.
			Secrets: config.SecretsConfig{EnvironmentSessionSecret: "test-session-secret"},
		},
		App: composition.NewApp(),
	}
	deps.Infra.Ecosystem = eco
	deps.Infra.VCSRegistry = stubVCSRegistry{}

	if err := WireWorkers(deps.Config, deps, &state{}, context.Background()); err != nil {
		t.Fatal(err)
	}

	deps.App.Build()
	scope := deps.App.NewScope()
	defer scope.Close()
	// The image-build use case is registered past that guard, by this path only,
	// and resolves without other DI dependencies.
	if _, err := di.Get[*buildimage.UseCase](scope); err != nil {
		t.Fatalf("build-image use case not registered by the worker path: %v", err)
	}
}
