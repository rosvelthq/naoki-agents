package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/library/mcpserverstest"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	"naokiagents/service/core/domain/mcpserver"
)

func TestExecute_SortsAndComputesStaticStatus(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		ListAllFn: func(context.Context) ([]mcpserver.MCPServer, error) {
			return []mcpserver.MCPServer{
				{ID: "z", Name: "zeta", URL: "https://z/", Enabled: true},
				{ID: "a", Name: "alpha", URL: "https://a/", Enabled: false},
			}, nil
		},
	}
	uc := list.NewUseCase(repo, nil)

	resp, err := uc.Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Servers) != 2 || resp.Servers[0].Name != "alpha" || resp.Servers[1].Name != "zeta" {
		t.Fatalf("unexpected order: %+v", resp.Servers)
	}
	if resp.Servers[0].Status != mcpserver.StatusStatic {
		t.Fatalf("status = %q, want static", resp.Servers[0].Status)
	}
}
