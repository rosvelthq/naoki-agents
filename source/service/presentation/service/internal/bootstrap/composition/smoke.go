package composition

import (
	"fmt"
	"reflect"

	"naokiagents/service/infrastructure/di"
)

// SmokeResolve builds every registered type once in a throwaway scope so a
// wiring mistake (missing registration, builder panic) fails at boot instead
// of on the first request that hits the broken path. Call it after all
// registration stages have run.
func SmokeResolve(app *App) error {
	scope := app.NewScope()
	for _, t := range app.Container().Types() {
		if err := smokeResolveOne(scope, t); err != nil {
			return err
		}
	}
	return nil
}

func smokeResolveOne(scope *di.Scope, t reflect.Type) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("di smoke resolve %v: %v", t, r)
		}
	}()
	di.ResolveType(scope, t)
	return nil
}
