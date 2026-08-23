package turngate_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/services/sessions/turngate"
)

func TestInterruptCancelsContext(t *testing.T) {
	g := turngate.NewService()
	ctx, end := g.Begin(context.Background(), "t1")
	defer end()

	if !g.Active("t1") {
		t.Fatal("expected active turn")
	}
	if !g.Interrupt("t1") {
		t.Fatal("expected interrupt true")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context not cancelled")
	}
}

func TestInterruptMissing(t *testing.T) {
	g := turngate.NewService()
	if g.Interrupt("missing") {
		t.Fatal("expected false")
	}
}

func TestEndClearsActive(t *testing.T) {
	g := turngate.NewService()
	_, end := g.Begin(context.Background(), "t1")
	end()
	if g.Active("t1") {
		t.Fatal("expected cleared")
	}
}
