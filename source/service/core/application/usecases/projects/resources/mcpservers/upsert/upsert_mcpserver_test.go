package upsert_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/library/mcpserverstest"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	"naokiagents/service/core/domain/mcpserver"
)

func TestExecute_UpsertsWithFlagsAndHeaders(t *testing.T) {
	var saved mcpserver.MCPServer
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(_ context.Context, s mcpserver.MCPServer) error { saved = s; return nil },
	}
	uc := upsert.NewUseCase(repo)

	resp, err := uc.Execute(context.Background(), upsert.Command{
		Name: "my-api", URL: "https://mcp.example.com/", Enabled: true,
		IsOrgScoped: true, IsAllProjects: false,
		Headers: map[string]string{"Authorization": "Bearer sk-123"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Name != "my-api" || !saved.IsOrgScoped || saved.IsAllProjects {
		t.Fatalf("saved flags wrong: %+v", saved)
	}
	if saved.Headers["Authorization"] != "Bearer sk-123" {
		t.Fatalf("header not passed cleartext to repo: %q", saved.Headers["Authorization"])
	}
	if !resp.IsOrgScoped || resp.Name != "my-api" {
		t.Fatalf("response = %+v", resp)
	}
}

func TestExecute_RejectsInvalidInput(t *testing.T) {
	uc := upsert.NewUseCase(&mcpserverstest.FakeRepo{})
	cases := []upsert.Command{
		{Name: "Bad_Name", URL: "https://x/"},
		{Name: "ok", URL: "http://insecure/"},
		{Name: "ok", URL: ""},
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}
