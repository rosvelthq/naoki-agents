package upsert_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/library/mcpserverstest"
	"naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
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

func TestNewUseCase_PanicsWithoutRepo(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	upsert.NewUseCase(nil, currentorganization.New("org-1"), &testutil.MockEntitlementsService{})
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

// Local port fakes avoid importing sibling capability test libraries
// (subject boundary for resources vs capabilities).
type probeOAuthClient struct {
	discovery         output.MCPDiscovery
	discoverErr       error
	lastDiscoverURL   string
	discoverCallCount int
}

func (f *probeOAuthClient) Discover(_ context.Context, serverURL string) (output.MCPDiscovery, error) {
	f.lastDiscoverURL = serverURL
	f.discoverCallCount++
	return f.discovery, f.discoverErr
}
func (f *probeOAuthClient) Register(context.Context, output.MCPDiscovery, string) (string, error) {
	return "", nil
}
func (f *probeOAuthClient) AuthorizeURL(output.MCPDiscovery, string, string, string, string) string {
	return ""
}
func (f *probeOAuthClient) ExchangeCode(context.Context, output.MCPDiscovery, string, string, string, string) (output.MCPOAuthTokens, error) {
	return output.MCPOAuthTokens{}, nil
}
func (f *probeOAuthClient) Refresh(context.Context, output.MCPDiscovery, string, string) (output.MCPOAuthTokens, error) {
	return output.MCPOAuthTokens{}, nil
}

type probeConnectionStore struct {
	discoveryUpserts []struct {
		OrgID, ServerID string
		Raw             json.RawMessage
	}
}

func (f *probeConnectionStore) Get(context.Context, string, string) (*output.MCPConnection, error) {
	return nil, nil
}
func (f *probeConnectionStore) UpsertDiscovery(_ context.Context, orgID, serverID string, raw json.RawMessage) error {
	f.discoveryUpserts = append(f.discoveryUpserts, struct {
		OrgID, ServerID string
		Raw             json.RawMessage
	}{OrgID: orgID, ServerID: serverID, Raw: append(json.RawMessage(nil), raw...)})
	return nil
}
func (f *probeConnectionStore) DeleteByServer(context.Context, string, string) error { return nil }
func (f *probeConnectionStore) BeginHandshake(context.Context, string, output.MCPHandshake) error {
	return nil
}
func (f *probeConnectionStore) ConsumeHandshake(context.Context, string, string) (*output.MCPHandshake, error) {
	return nil, nil
}
func (f *probeConnectionStore) SaveTokens(context.Context, string, string, output.MCPTokens) error {
	return nil
}
func (f *probeConnectionStore) AccessTokenFor(context.Context, string, string) (*output.MCPTokens, error) {
	return nil, nil
}

func TestExecute_ProbesOAuthDiscoveryAfterUpsert(t *testing.T) {
	const serverID = "srv-1"
	calls := 0
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(context.Context, mcpserver.MCPServer) error { return nil },
		GetByNameFn: func(_ context.Context, name string) (*mcpserver.MCPServer, error) {
			calls++
			if calls == 1 {
				return nil, nil // pre-upsert: not found → entitlements check
			}
			return &mcpserver.MCPServer{
				ID: serverID, Name: name, URL: "https://mcp.example.com/mcp", Enabled: true,
			}, nil
		},
	}

	oauth := &probeOAuthClient{
		discovery: output.MCPDiscovery{Raw: []byte(`{"issuer":"https://as.example"}`)},
	}
	store := &probeConnectionStore{}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), &testutil.MockEntitlementsService{}).
		WithOAuthProbe(oauth, store)

	cmd := validMCP()
	cmd.URL = "https://mcp.example.com/mcp"
	cmd.Headers = nil
	if _, err := uc.Execute(context.Background(), cmd); err != nil {
		t.Fatal(err)
	}
	if oauth.discoverCallCount != 1 || oauth.lastDiscoverURL != "https://mcp.example.com/mcp" {
		t.Fatalf("discover calls=%d url=%q", oauth.discoverCallCount, oauth.lastDiscoverURL)
	}
	if len(store.discoveryUpserts) != 1 {
		t.Fatalf("discovery upserts = %d", len(store.discoveryUpserts))
	}
	up := store.discoveryUpserts[0]
	if up.OrgID != "org-1" || up.ServerID != serverID || string(up.Raw) != `{"issuer":"https://as.example"}` {
		t.Fatalf("upsert = %+v", up)
	}
}

func TestExecute_ProbeFailureDoesNotFailUpsert(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(context.Context, mcpserver.MCPServer) error { return nil },
		GetByNameFn: func(context.Context, string) (*mcpserver.MCPServer, error) {
			return &mcpserver.MCPServer{ID: "s1", Name: "my-api", URL: "https://mcp.example.com/"}, nil
		},
	}
	oauth := &probeOAuthClient{discoverErr: errors.New("network")}
	store := &probeConnectionStore{}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), &testutil.MockEntitlementsService{}).
		WithOAuthProbe(oauth, store)
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatalf("upsert should succeed despite probe err: %v", err)
	}
	if len(store.discoveryUpserts) != 0 {
		t.Fatalf("unexpected discovery upserts: %d", len(store.discoveryUpserts))
	}
}

var (
	_ output.MCPOAuthClient     = (*probeOAuthClient)(nil)
	_ output.MCPConnectionStore = (*probeConnectionStore)(nil)
)

// Without WithOAuthProbe the use case holds no oauth/connection ports, so
// Execute must complete with zero network I/O instead of panicking on a nil
// port. Guards the nil check in probeOAuthDiscovery.
func TestExecute_WithoutOAuthProbe_DoesNoDiscovery(t *testing.T) {
	repo := &mcpserverstest.FakeRepo{
		UpsertFn: func(context.Context, mcpserver.MCPServer) error { return nil },
		GetByNameFn: func(_ context.Context, name string) (*mcpserver.MCPServer, error) {
			return &mcpserver.MCPServer{ID: "s1", Name: name, URL: "https://mcp.example.com/"}, nil
		},
	}
	uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), &testutil.MockEntitlementsService{})
	if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
		t.Fatalf("upsert without probe: %v", err)
	}
}

// A half-wired caller must degrade to probe-off, not run the probe against a
// nil counterpart. Guards the both-or-neither rule in WithOAuthProbe.
func TestWithOAuthProbe_PartialWiringLeavesProbeOff(t *testing.T) {
	for _, tc := range []struct {
		name  string
		oauth output.MCPOAuthClient
		store output.MCPConnectionStore
	}{
		{"nil store", &probeOAuthClient{discovery: output.MCPDiscovery{Raw: []byte(`{}`)}}, nil},
		{"nil oauth", nil, &probeConnectionStore{}},
		{"both nil", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mcpserverstest.FakeRepo{
				UpsertFn: func(context.Context, mcpserver.MCPServer) error { return nil },
				GetByNameFn: func(_ context.Context, name string) (*mcpserver.MCPServer, error) {
					return &mcpserver.MCPServer{ID: "s1", Name: name, URL: "https://mcp.example.com/"}, nil
				},
			}
			uc := upsert.NewUseCase(repo, currentorganization.New("org-1"), &testutil.MockEntitlementsService{}).
				WithOAuthProbe(tc.oauth, tc.store)
			if _, err := uc.Execute(context.Background(), validMCP()); err != nil {
				t.Fatalf("upsert with partial probe wiring: %v", err)
			}
			if oc, ok := tc.oauth.(*probeOAuthClient); ok && oc.discoverCallCount != 0 {
				t.Fatalf("discover ran with a nil store: %d calls", oc.discoverCallCount)
			}
			if st, ok := tc.store.(*probeConnectionStore); ok && len(st.discoveryUpserts) != 0 {
				t.Fatalf("store written with a nil oauth client: %d", len(st.discoveryUpserts))
			}
		})
	}
}
