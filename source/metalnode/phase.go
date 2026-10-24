package main

import (
	"context"
	"log"
	"time"
)

// Phase labels are static or numeric; IDs are validated project IDs or hex prefixes.
// Never pass commands, image references, environment values or paths here.
type phaseScope struct{ op, id, prefix string }
type phaseKey struct{}

func withPhases(ctx context.Context, op, id string) context.Context {
	return context.WithValue(ctx, phaseKey{}, phaseScope{op: op, id: id})
}

func startPhase(ctx context.Context, name string) func() {
	if ctx == nil {
		return func() {}
	}
	scope, ok := ctx.Value(phaseKey{}).(phaseScope)
	if !ok {
		return func() {}
	}
	start := time.Now()
	done := false
	return func() {
		if done {
			return
		}
		done = true
		log.Printf("phase op=%s id=%s name=%s%s ms=%d", scope.op, scope.id, scope.prefix, name, time.Since(start).Milliseconds())
	}
}
