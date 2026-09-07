package docker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"naokiagents/service/core/ports/output/pod"
)

func TestEcosystem_BootRejectedAfterDisconnect(t *testing.T) {
	g := &Ecosystem{rt: &Runtime{}, envs: make(map[string]*dockerPod)}
	if err := g.Disconnect(); err != nil {
		t.Fatal(err)
	}
	_, err := g.Boot(context.Background(), "ws", pod.Spec{
		Image:       "alpine:3.20",
		NetMode: pod.NetNone,
	})
	if !errors.Is(err, pod.ErrEcosystemDisconnected) {
		t.Fatalf("got %v, want ErrEnvironmentGroupDisconnected", err)
	}
}

func TestEcosystem_DisconnectTwiceIsNoOp(t *testing.T) {
	g := &Ecosystem{disconnected: true}
	if err := g.Disconnect(); err != nil {
		t.Fatal(err)
	}
}

func TestDockerPod_KeyIsServiceNameRefIsRuntimeID(t *testing.T) {
	e := &dockerPod{id: "ctr-abc", key: "web", active: true}
	if e.Key() != "web" {
		t.Fatalf("Key()=%q want web", e.Key())
	}
	if e.Ref() != "ctr-abc" {
		t.Fatalf("Ref()=%q want ctr-abc", e.Ref())
	}
}

func TestDockerEnvironment_ExecRejectedAfterDisconnect(t *testing.T) {
	e := &dockerPod{id: "ctr", key: "ws", active: true}
	e.active = false
	_, err := e.Exec(context.Background(), []string{"true"}, "/")
	if err != pod.ErrPodNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestDockerEnvironment_disconnectSetsInactiveUnderLock(t *testing.T) {
	e := &dockerPod{id: "ctr", active: true}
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
	if err != pod.ErrPodNotFound {
		t.Fatalf("got %v", err)
	}
}
