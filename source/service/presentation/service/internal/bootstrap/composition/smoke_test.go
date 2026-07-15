package composition_test

import (
	"strings"
	"testing"

	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
)

type smokeDep struct{ ok bool }

type smokeConsumer struct{ dep *smokeDep }

func TestSmokeResolve_HealthyGraph(t *testing.T) {
	t.Parallel()
	app := composition.NewApp()
	composition.AddScoped(app, func(di.Resolver) (*smokeDep, error) {
		return &smokeDep{ok: true}, nil
	})
	composition.AddScoped(app, func(r di.Resolver) (*smokeConsumer, error) {
		return &smokeConsumer{dep: di.MustGet[*smokeDep](r)}, nil
	})

	if err := composition.SmokeResolve(app); err != nil {
		t.Fatalf("expected healthy graph, got: %v", err)
	}
}

func TestSmokeResolve_MissingRegistrationFailsWithType(t *testing.T) {
	t.Parallel()
	app := composition.NewApp()
	composition.AddScoped(app, func(r di.Resolver) (*smokeConsumer, error) {
		return &smokeConsumer{dep: di.MustGet[*smokeDep](r)}, nil
	})

	err := composition.SmokeResolve(app)
	if err == nil {
		t.Fatal("expected error for unresolvable dependency")
	}
	if !strings.Contains(err.Error(), "smokeConsumer") && !strings.Contains(err.Error(), "smokeDep") {
		t.Fatalf("error should name the failing type, got: %v", err)
	}
}

func TestSmokeResolve_BuilderPanicBecomesError(t *testing.T) {
	t.Parallel()
	app := composition.NewApp()
	composition.AddScoped(app, func(di.Resolver) (*smokeDep, error) {
		panic("bad wiring")
	})

	err := composition.SmokeResolve(app)
	if err == nil {
		t.Fatal("expected error for panicking builder")
	}
	if !strings.Contains(err.Error(), "bad wiring") {
		t.Fatalf("error should carry the panic message, got: %v", err)
	}
}
