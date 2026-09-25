package mock

import (
	"context"
	"testing"

	"naokiagents/services/ecosystem/internal/pod"
)

func TestMockEnvironment_StatusAfterDisconnect(t *testing.T) {
	rt := &Runtime{}
	g := newEcosystem(rt, "")
	env, err := g.Boot(context.Background(), "ws", pod.Spec{
		Image:   "img",
		NetMode: pod.NetNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	if env.Status() != pod.StatusActive {
		t.Fatalf("before disconnect: %v", env.Status())
	}
	if err := env.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if env.Status() != pod.StatusDisconnected {
		t.Fatalf("after disconnect: %v", env.Status())
	}
}
