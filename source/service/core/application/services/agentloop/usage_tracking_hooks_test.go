package agentloop_test

import (
	"context"
	"reflect"
	"testing"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime"
)

type eventsRecorder struct{ got *agentloop.RunEvents }

func (r *eventsRecorder) Run(_ context.Context, in agentruntime.Input) (agentruntime.Result, error) {
	r.got = in.Events
	return agentruntime.Result{StopReason: agentloop.StopDone}, nil
}

// TrackUsage wraps every production loop. It rebuilt RunEvents field by field
// and dropped ShouldStop, so a durable interrupt never reached the engine and
// the turn ended as PROVIDER_ERROR (e2e E4). Every hook the caller sets must
// reach the inner loop, including hooks added to RunEvents later.
func TestTrackUsage_PassesEveryHookThrough(t *testing.T) {
	var orig agentloop.RunEvents
	v := reflect.ValueOf(&orig).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() != reflect.Func {
			continue
		}
		f.Set(reflect.MakeFunc(f.Type(), func([]reflect.Value) []reflect.Value {
			out := make([]reflect.Value, f.Type().NumOut())
			for j := range out {
				out[j] = reflect.Zero(f.Type().Out(j))
			}
			return out
		}))
	}

	inner := &eventsRecorder{}
	loop := agentloop.TrackUsage(inner, &fakeUsageRepo{}, priced(20_000), output.Discard)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{
		Events: &orig,
		Usage:  llmusage.Attribution{OrganizationID: "org-1", TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread, PlateID: "thread-1"},
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inner.got == nil {
		t.Fatal("inner loop got no events")
	}
	got := reflect.ValueOf(inner.got).Elem()
	for i := 0; i < got.NumField(); i++ {
		if got.Field(i).Kind() == reflect.Func && got.Field(i).IsNil() {
			t.Errorf("RunEvents.%s was set by the caller but dropped by TrackUsage", got.Type().Field(i).Name)
		}
	}
}
