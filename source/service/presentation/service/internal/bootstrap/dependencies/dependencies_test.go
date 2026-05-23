package dependencies_test

import (
	"errors"
	"strings"
	"testing"

	environmentmock "naokiagents/service/adapters/environments/mock"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

type closeFailProvider struct {
	*environmentmock.Provider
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
	d := &dependencies.Dependencies{
		Infra: dependencies.InfraDeps{
			EnvironmentsProvider: &closeFailProvider{Provider: environmentmock.NewProvider()},
		},
	}
	err := d.Close()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "environments provider close failed") {
		t.Fatalf("error = %v", err)
	}
}
