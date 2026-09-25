package dependencies_test

import (
	"errors"
	"strings"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	environmentmock "naokiagents/services/ecosystem/mock"
)

type closeFailProvider struct {
	*environmentmock.Adapter
}

func (c *closeFailProvider) Close() error {
	return errors.New("environments provider close failed")
}

func TestDependencies_CloseNilDeps(t *testing.T) {
	d := &dependencies.Dependencies{}
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestDependencies_CloseJoinsRuntimeError(t *testing.T) {
	adapter, err := environmentmock.New()
	if err != nil {
		t.Fatal(err)
	}
	d := &dependencies.Dependencies{
		Infra: dependencies.InfraDeps{
			Ecosystem: &closeFailProvider{Adapter: adapter},
		},
	}
	err = d.Close()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "environments provider close failed") {
		t.Fatalf("error = %v", err)
	}
}
