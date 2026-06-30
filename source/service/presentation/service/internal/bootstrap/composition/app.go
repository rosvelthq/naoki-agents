package composition

import (
	"naokiagents/service/infrastructure/di"
)

// App is the composition root: registers the DI graph and creates org-scoped scopes.
type App struct {
	container *di.Container
}

// NewApp builds an App with an empty container. Call RegisterAll before use.
func NewApp() *App {
	return &App{container: di.New()}
}

// Container exposes the underlying DI container for registration during bootstrap.
func (a *App) Container() *di.Container {
	return a.container
}

// NewScope creates an isolated DI scope with the registered graph.
func (a *App) NewScope() *di.Scope {
	return a.container.NewScope()
}
