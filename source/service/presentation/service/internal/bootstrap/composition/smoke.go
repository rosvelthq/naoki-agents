package composition

import (
	"fmt"

	"naokiagents/service/infrastructure/di"
)

// SmokeResolve builds every registration tracked via AddScoped/AddSingleton once
// in a throwaway scope so a wiring mistake fails at boot instead of on the first
// request that hits the broken path. Calls Build if the app is not yet built.
func SmokeResolve(app *App) error {
	if app.container == nil {
		app.Build()
	}
	scope := app.NewScope()
	defer scope.Close()
	for i, registration := range app.smoke {
		if err := smokeOne(scope, i, registration); err != nil {
			return err
		}
	}
	return nil
}

func smokeOne(scope *di.Scope, i int, registration smokeRegistration) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("di smoke resolve #%d (%s): %v", i, registration.typeName, r)
		}
	}()
	if err := registration.resolve(scope); err != nil {
		return fmt.Errorf("di smoke resolve #%d (%s): %w", i, registration.typeName, err)
	}
	return nil
}
