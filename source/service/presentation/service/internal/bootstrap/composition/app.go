package composition

import (
	"fmt"
	"reflect"

	"naokiagents/service/infrastructure/di"
)

type smokeRegistration struct {
	typeName string
	resolve  func(di.Resolver) error
}

// App is the composition root: registers the DI graph and creates org-scoped scopes.
type App struct {
	builder   *di.Builder
	container *di.Container
	smoke     []smokeRegistration
}

// NewApp builds an App with an empty builder. Call Add* / RegisterAll, then Build before use.
func NewApp() *App {
	return &App{builder: di.NewBuilder()}
}

// Builder exposes the mutable registration target before Build.
func (a *App) Builder() *di.Builder {
	return a.builder
}

// Build freezes registrations into a container. Idempotent after the first call.
func (a *App) Build() *di.Container {
	if a.container == nil {
		a.container = a.builder.Build()
	}
	return a.container
}

// Container returns the built container, building once if needed.
func (a *App) Container() *di.Container {
	return a.Build()
}

// NewScope creates an isolated DI scope with the registered graph.
func (a *App) NewScope() *di.Scope {
	return a.Container().NewScope()
}

// AddScoped registers a scoped factory and tracks it for SmokeResolve.
func AddScoped[T any](app *App, factory di.Factory[T]) {
	if err := di.AddScoped(app.builder, factory); err != nil {
		panic(fmt.Sprintf("di AddScoped: %v", err))
	}
	app.smoke = append(app.smoke, smokeRegistration{
		typeName: registeredTypeName[T](),
		resolve: func(r di.Resolver) error {
			_, err := di.Get[T](r)
			return err
		},
	})
}

// AddSingleton registers a singleton factory and tracks it for SmokeResolve.
func AddSingleton[T any](app *App, factory di.Factory[T]) {
	if err := di.AddSingleton(app.builder, factory); err != nil {
		panic(fmt.Sprintf("di AddSingleton: %v", err))
	}
	app.smoke = append(app.smoke, smokeRegistration{
		typeName: registeredTypeName[T](),
		resolve: func(r di.Resolver) error {
			_, err := di.Get[T](r)
			return err
		},
	})
}

func registeredTypeName[T any]() string {
	t := reflect.TypeOf((*T)(nil)).Elem()
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if pkg := t.PkgPath(); pkg != "" {
		return pkg + "." + t.Name()
	}
	return reflect.TypeOf((*T)(nil)).Elem().String()
}
