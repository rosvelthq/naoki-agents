package mock

import (
	"context"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestMockEnvironment_StatusAfterDisconnect(t *testing.T) {
	rt := &Runtime{}
	g := NewEnvironmentsGroup(rt)
	env, err := g.Boot(context.Background(), "ws", output.EnvironmentConfig{
		Image:       "img",
		NetworkMode: output.NetworkNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	if env.Status() != output.EnvironmentActive {
		t.Fatalf("before disconnect: %v", env.Status())
	}
	if err := env.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if env.Status() != output.EnvironmentDisconnected {
		t.Fatalf("after disconnect: %v", env.Status())
	}
}
