package upsert_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/library/mcpserverstest"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/mcpserver"
)

func validMCP() upsert.Command {
	return upsert.Command{
		Name: "my-api", URL: "https://mcp.example.com/", Enabled: true,
		IsOrgScoped: true, IsAllProjects: false,
		Headers: map[string]string{"Authorization": "Bearer sk-123"},
	}
}

func TestNewUseCase_PanicsWithoutCurrentOrganization(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	upsert.NewUseCase(&mcpserverstest.FakeRepo{}, nil, &testutil.MockEntitlementsService{})
}

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	upsert.NewUseCase(&mcpserverstest.FakeRepo{}, currentorganization.New("org-1"), nil)
}

func TestExecute_UpsertsWithFlagsAndHeaders(t *testing.T) {
	var saved mcpserver.MCPServer
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(_ context.Context, s mcpserver.MCPServer) error { saved = s; return nil },
	}
	ent := &testutil.MockEntitlementsService{}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)

	resp, err := uc.Execute(context.Background(), validMCP())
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
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureMCPServers || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_RejectsInvalidInput(t *testing.T) {
	uc := upsert.NewUseCase(&mcpserverstest.FakeRepo{}, currentorganization.New("org-1"), &testutil.MockEntitlementsService{})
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

func TestExecute_ChecksMCPBeforeInsert(t *testing.T) {
	var order []string
	repo := &mcpserverstest.FakeRepo{
		GetByNameFn: func(context.Context, string) (*mcpserver.MCPServer, error) { return nil, nil },
		UpsertFn: func(_ context.Context, _ mcpserver.MCPServer) error {
			order = append(order, "write")
			return nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
}

func TestExecute_LimitReachedSkipsInsert(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(_ context.Context, _ mcpserver.MCPServer) error {
			t.Fatal("Upsert must not run when MCP servers are full")
			return nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureMCPServers, 2, 2)
		},
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	_, err := uc.Execute(context.Background(), validMCP())
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_CountFailureSkipsInsert(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(_ context.Context, _ mcpserver.MCPServer) error {
			t.Fatal("Upsert must not run when count fails")
			return nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	if _, err := uc.Execute(context.Background(), validMCP()); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_UnlimitedAllowsInsert(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error { return nil },
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatal(err)
	}
}

func TestExecute_UpdateSkipsQuota(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		GetByNameFn: func(_ context.Context, name string) (*mcpserver.MCPServer, error) {
			return &mcpserver.MCPServer{Name: name}, nil
		},
	}
	ent := &testutil.MockEntitlementsService{}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 0 {
		t.Fatalf("Check count = %d, want 0", ent.CheckCount)
	}
}

func TestExecute_SequentialInsertThenUpdate(t *testing.T) {
	existing := map[string]*mcpserver.MCPServer{}
	repo := &mcpserverstest.FakeRepo{
		GetByNameFn: func(_ context.Context, name string) (*mcpserver.MCPServer, error) {
			return existing[name], nil
		},
		UpsertFn: func(_ context.Context, s mcpserver.MCPServer) error {
			cp := s
			existing[s.Name] = &cp
			return nil
		},
	}
	ent := &testutil.MockEntitlementsService{}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), ent)
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 1 {
		t.Fatalf("insert Check count = %d, want 1", ent.CheckCount)
	}
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 1 {
		t.Fatalf("update Check count = %d, want 1", ent.CheckCount)
	}
}

func TestExecute_WriteFailurePreserved(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(_ context.Context, _ mcpserver.MCPServer) error {
			return errors.New("upsert failed")
		},
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), &testutil.MockEntitlementsService{})
	_, err := uc.Execute(context.Background(), validMCP())
	if err == nil || err.Error() != "upsert failed" {
		t.Fatalf("err = %v, want upsert failed", err)
	}
}
