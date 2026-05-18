package dependencies_test

import (
	"errors"
	"strings"
	"testing"

	containermock "naokiagents/service/adapters/container/mock"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

type closeFailRT struct {
	*containermock.Runtime
}

func (c *closeFailRT) Close() error {
	return errors.New("runtime close failed")
}

func TestDependencies_CloseNilDeps(t *testing.T) {
	d := &dependencies.Dependencies{}
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestDependencies_CloseJoinsRuntimeError(t *testing.T) {
	d := &dependencies.Dependencies{
		Infra: dependencies.InfraDeps{
			ContainerRuntime: &closeFailRT{Runtime: &containermock.Runtime{}},
		},
	}
	err := d.Close()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "runtime close failed") {
		t.Fatalf("error = %v", err)
	}
}
