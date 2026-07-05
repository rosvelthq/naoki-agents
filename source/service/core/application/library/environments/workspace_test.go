package environments

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
)

func TestAssertHostPortBindingsUnique_conflict(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "backend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
		{ShortName: "frontend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080:8080"}}}},
	}
	err := AssertHostPortBindingsUnique(workspaces)
	if err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestAssertEnvironmentPortsPublished_requiresHost(t *testing.T) {
	workspaces := []proclib.WorkspaceEnv{
		{ShortName: "backend", Naoki: naokifile.Naokifile{Image: naokifile.Image{Ports: []string{"8080"}}}},
	}
	err := AssertEnvironmentPortsPublished(workspaces)
	if err == nil || !strings.Contains(err.Error(), "host:container") {
		t.Fatalf("expected publish error, got %v", err)
	}
}
