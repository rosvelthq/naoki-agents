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
	c := app.Container()
	di.Register(c, di.Scoped, func(_ *di.Scope) *smokeDep { return &smokeDep{ok: true} })
	di.Register(c, di.Scoped, func(s *di.Scope) *smokeConsumer {
		return &smokeConsumer{dep: di.Resolve[*smokeDep](s)}
	})

	if err := composition.SmokeResolve(app); err != nil {
		t.Fatalf("expected healthy graph, got: %v", err)
	}
}

func TestSmokeResolve_MissingRegistrationFailsWithType(t *testing.T) {
	t.Parallel()
	app := composition.NewApp()
	c := app.Container()
	di.Register(c, di.Scoped, func(s *di.Scope) *smokeConsumer {
		return &smokeConsumer{dep: di.Resolve[*smokeDep](s)} // *smokeDep never registered
	})

	err := composition.SmokeResolve(app)
	if err == nil {
		t.Fatal("expected error for unresolvable dependency")
	}
	if !strings.Contains(err.Error(), "smokeConsumer") {
		t.Fatalf("error should name the failing type, got: %v", err)
	}
}

func TestSmokeResolve_BuilderPanicBecomesError(t *testing.T) {
	t.Parallel()
	app := composition.NewApp()
	c := app.Container()
	di.Register(c, di.Scoped, func(_ *di.Scope) *smokeDep {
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
