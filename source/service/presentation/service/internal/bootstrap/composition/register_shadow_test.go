package composition_test

import (
	"reflect"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/composition"
)

// A struct that embeds RegisterDeps and redeclares one of its field names
// shadows it: inside this package the selector deps.X then reads the outer
// field, and the construction site may only ever have filled the inner one — or
// neither. Nothing about that is a compile error, and no unit test resolves the
// real DI graph, so the mistake reaches boot.
//
// It did. WorkerRegisterDeps redeclared Ecosystem, wire/workers.go never set the
// shadow, and RegisterWorkerUseCases returned early in every deployment:
// SmokeResolve failed at startup on workspace.Service while the whole battery
// stayed green. VCSRegistry, WebSearch, WebFetch and SMTPOutboundFrom were
// shadowed the same way and only escaped because that literal happened to fill
// the outer copy.
//
// Add the new type to this list when a struct starts embedding RegisterDeps.
func TestRegisterDeps_EmbeddersDeclareNoShadowingField(t *testing.T) {
	base := reflect.TypeOf(composition.RegisterDeps{})
	declared := make(map[string]struct{}, base.NumField())
	for i := range base.NumField() {
		declared[base.Field(i).Name] = struct{}{}
	}

	for _, outer := range []reflect.Type{
		reflect.TypeOf(composition.WorkerRegisterDeps{}),
		reflect.TypeOf(composition.VCSOrgRegisterDeps{}),
	} {
		embeds := false
		for i := range outer.NumField() {
			if f := outer.Field(i); f.Anonymous && f.Type == base {
				embeds = true
			}
		}
		if !embeds {
			t.Errorf("%s no longer embeds RegisterDeps; drop it from this list", outer.Name())
			continue
		}
		for i := range outer.NumField() {
			f := outer.Field(i)
			if f.Anonymous {
				continue
			}
			if _, ok := declared[f.Name]; ok {
				t.Errorf("%s.%s shadows RegisterDeps.%s: remove it and set the embedded field at the construction site",
					outer.Name(), f.Name, f.Name)
			}
		}
	}
}
