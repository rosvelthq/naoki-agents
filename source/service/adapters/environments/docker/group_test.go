package docker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestEnvironmentsGroup_BootRejectedAfterDisconnect(t *testing.T) {
	g := &EnvironmentsGroup{rt: &Runtime{}, envs: make(map[string]*dockerEnvironment)}
	if err := g.Disconnect(); err != nil {
		t.Fatal(err)
	}
	_, err := g.Boot(context.Background(), "ws", output.EnvironmentConfig{
		Image:       "alpine:3.20",
		NetworkMode: output.NetworkNone,
	})
	if !errors.Is(err, output.ErrEnvironmentGroupDisconnected) {
		t.Fatalf("got %v, want ErrEnvironmentGroupDisconnected", err)
	}
}

func TestEnvironmentsGroup_DisconnectTwiceIsNoOp(t *testing.T) {
	g := &EnvironmentsGroup{disconnected: true}
	if err := g.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestDockerEnvironment_ExecRejectedAfterDisconnect(t *testing.T) {
	e := &dockerEnvironment{id: "ctr", active: true}
	e.active = false
	_, err := e.Exec(context.Background(), []string{"true"}, "/")
	if err != output.ErrEnvironmentNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestDockerEnvironment_disconnectSetsInactiveUnderLock(t *testing.T) {
	e := &dockerEnvironment{id: "ctr", active: true}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.mu.Lock()
		e.active = false
		e.mu.Unlock()
	}()
	wg.Wait()
	_, err := e.Exec(context.Background(), []string{"true"}, "/")
	if err != output.ErrEnvironmentNotFound {
		t.Fatalf("got %v", err)
	}
}
