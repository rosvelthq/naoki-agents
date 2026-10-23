package llmregistry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type byokTestClient struct {
	calls int
	err   error
}

func (c *byokTestClient) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	c.calls++
	return output.LLMCompleteResult{Usage: output.LLMTokenUsage{TotalTokens: 1}}, c.err
}
func (c *byokTestClient) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	c.calls++
	return output.LLMSendResponse{Usage: output.LLMTokenUsage{TotalTokens: 1}}, c.err
}
func (*byokTestClient) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type byokTestRepo struct {
	asked      llmcredential.Provider
	credential *llmcredential.Credential
	status     llmcredential.Status
}

func (r *byokTestRepo) List(context.Context, string) ([]llmcredential.Credential, error) {
	return nil, nil
}
func (r *byokTestRepo) Get(context.Context, string, string) (*llmcredential.Credential, error) {
	return r.credential, nil
}
func (r *byokTestRepo) GetByProvider(_ context.Context, _ string, provider llmcredential.Provider) (*llmcredential.Credential, error) {
	r.asked = provider
	return r.credential, nil
}
func (r *byokTestRepo) Upsert(context.Context, llmcredential.Credential) (llmcredential.Credential, error) {
	return llmcredential.Credential{}, nil
}
func (r *byokTestRepo) Delete(context.Context, string, string) error { return nil }
func (r *byokTestRepo) SetVerification(_ context.Context, _, _ string, status llmcredential.Status, _ *time.Time, _ string) error {
	r.status = status
	return nil
}
func (r *byokTestRepo) CountByOrganization(context.Context, string) (int64, error) { return 1, nil }

func cachedBYOKRegistry(orgClient, platformClient output.LLMClient, repo *byokTestRepo) *Registry {
	credential := repo.credential
	return &Registry{
		byName: map[string]output.LLMClient{"openai": platformClient}, declared: map[string]struct{}{"openai": {}},
		providers: map[string]string{},
		byok:      &byokState{repo: repo, keys: byokTestKeys{}, cache: map[string]cachedOrgClient{credential.ID: {updatedAt: credential.UpdatedAt, client: orgClient}}},
	}
}

type byokTestKeys struct{}

func (byokTestKeys) Seal(context.Context, string, []byte) ([]byte, error) { return nil, nil }
func (byokTestKeys) Open(context.Context, string, []byte) ([]byte, error) { return []byte("key"), nil }

func TestStrictRoutingClient_UsesOrgCredentialWhenPresent(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, Label: "team", Status: llmcredential.StatusActive}
	repo := &byokTestRepo{credential: credential}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	router := cachedBYOKRegistry(orgClient, platformClient, repo).StrictRoutingClient()
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	result, err := router.Complete(ctx, nil, output.LLMCompleteOptions{Model: "openai/gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if orgClient.calls != 1 || platformClient.calls != 0 || result.Usage.CredentialSource != output.CredentialSourceOrg {
		t.Fatalf("org calls=%d platform calls=%d source=%q", orgClient.calls, platformClient.calls, result.Usage.CredentialSource)
	}
}

func TestStrictRoutingClient_UsesPlatformWithoutOrgCredential(t *testing.T) {
	repo := &byokTestRepo{}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	r := &Registry{pricing: fixedLimitsCatalog{}, byName: map[string]output.LLMClient{"openai": platformClient}, declared: map[string]struct{}{"openai": {}}, providers: map[string]string{}, byok: &byokState{repo: repo, keys: byokTestKeys{}, cache: map[string]cachedOrgClient{}}}
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := r.StrictRoutingClient().Complete(ctx, nil, output.LLMCompleteOptions{Model: "openai/gpt-4o"}); err != nil {
		t.Fatal(err)
	}
	if orgClient.calls != 0 || platformClient.calls != 1 {
		t.Fatalf("org calls=%d platform calls=%d", orgClient.calls, platformClient.calls)
	}
}

func TestStrictRoutingClient_FailingOrgCredentialNeverFallsBack(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, Label: "team", Status: llmcredential.StatusActive}
	repo := &byokTestRepo{credential: credential}
	orgClient := &byokTestClient{err: fmt.Errorf("401: %w", output.ErrLLMUnauthorized)}
	platformClient := &byokTestClient{}
	router := cachedBYOKRegistry(orgClient, platformClient, repo).StrictRoutingClient()
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	_, err := router.Complete(ctx, nil, output.LLMCompleteOptions{Model: "openai/gpt-4o"})
	var failed *output.ErrBYOKCredentialFailed
	if !errors.As(err, &failed) {
		t.Fatalf("err=%v", err)
	}
	if platformClient.calls != 0 || repo.status != llmcredential.StatusFailing {
		t.Fatalf("platform calls=%d status=%q", platformClient.calls, repo.status)
	}
}

func TestStrictRoutingClient_CredentialMarkedFailingIsStillTheOnlyKey(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, Label: "team", Status: llmcredential.StatusFailing}
	repo := &byokTestRepo{credential: credential}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	router := cachedBYOKRegistry(orgClient, platformClient, repo).StrictRoutingClient()
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := router.Complete(ctx, nil, output.LLMCompleteOptions{Model: "openai/gpt-4o"}); err != nil {
		t.Fatal(err)
	}
	if orgClient.calls != 1 || platformClient.calls != 0 {
		t.Fatalf("org calls=%d platform calls=%d", orgClient.calls, platformClient.calls)
	}
	uses, err := router.(output.OrgLLMCredentialRouter).UsesOrgCredential(ctx, "openai/gpt-4o")
	if err != nil || !uses {
		t.Fatalf("uses=%v err=%v", uses, err)
	}
}

func TestFixedRouteClient_UsesOrgCredential(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, Label: "team", Status: llmcredential.StatusActive}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	r := cachedBYOKRegistry(orgClient, platformClient, &byokTestRepo{credential: credential})
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := r.Client("openai").SendMessage(ctx, nil, nil, output.LLMSendOptions{Model: "gpt-4o"}); err != nil {
		t.Fatal(err)
	}
	if orgClient.calls != 1 || platformClient.calls != 0 {
		t.Fatalf("org calls=%d platform calls=%d", orgClient.calls, platformClient.calls)
	}
}

func TestRotatedCredentialRebuildsClient(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, Label: "team", Status: llmcredential.StatusActive}
	stale := &byokTestClient{}
	r := cachedBYOKRegistry(stale, &byokTestClient{}, &byokTestRepo{credential: credential})
	credential.UpdatedAt = credential.UpdatedAt.Add(time.Second)
	client, _, found, err := r.byokClientForProvider(context.Background(), "org-1", llmcredential.ProviderOpenAI)
	if err != nil || !found || client == output.LLMClient(stale) {
		t.Fatalf("found=%v err=%v reused stale client", found, err)
	}
	if len(r.byok.cache) != 1 {
		t.Fatalf("cache entries=%d", len(r.byok.cache))
	}
}

func TestStrictRoutingClient_DeepSeekModelUsesOrgDeepSeekKey(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred-ds", Provider: llmcredential.ProviderDeepSeek, Label: "team", Status: llmcredential.StatusActive}
	repo := &byokTestRepo{credential: credential}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	r := &Registry{
		byName: map[string]output.LLMClient{"deepseek": platformClient}, declared: map[string]struct{}{"deepseek": {}},
		providers: map[string]string{},
		byok:      &byokState{repo: repo, keys: byokTestKeys{}, cache: map[string]cachedOrgClient{credential.ID: {updatedAt: credential.UpdatedAt, client: orgClient}}},
	}
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := r.StrictRoutingClient().Complete(ctx, nil, output.LLMCompleteOptions{Model: "deepseek/deepseek-v4-flash"}); err != nil {
		t.Fatal(err)
	}
	if repo.asked != llmcredential.ProviderDeepSeek || orgClient.calls != 1 || platformClient.calls != 0 {
		t.Fatalf("asked=%q org calls=%d platform calls=%d", repo.asked, orgClient.calls, platformClient.calls)
	}
}

func TestByokProvider_DeepSeekConnection(t *testing.T) {
	for _, tc := range []struct{ adapter, id, want string }{
		{"openai_compat", "deepseek", "deepseek"},
		{"deepseek", "DS", "deepseek"},
		{"openai_compat", "together", "openai"},
	} {
		if got := byokProvider(tc.adapter, tc.id); got != tc.want {
			t.Errorf("byokProvider(%q, %q) = %q, want %q", tc.adapter, tc.id, got, tc.want)
		}
	}
}

func TestStrictRoutingClient_CustomModelUsesOpaqueAPIIDAndNeverFallsBack(t *testing.T) {
	credential := &llmcredential.Credential{
		ID: "cred-custom", Provider: llmcredential.ProviderOpenAICompatible, Label: "team", Models: []string{"org/Model-B"},
	}
	repo := &byokTestRepo{credential: credential}
	orgClient, platformClient := &byokTestClient{}, &byokTestClient{}
	r := &Registry{
		byName: map[string]output.LLMClient{"openai": platformClient}, declared: map[string]struct{}{"custom": {}}, providers: map[string]string{},
		byok: &byokState{repo: repo, keys: byokTestKeys{}, cache: map[string]cachedOrgClient{credential.ID: {updatedAt: credential.UpdatedAt, client: orgClient}}},
	}
	ctx := input.WithContextOrganizationID(context.Background(), "org-1")
	if _, err := r.StrictRoutingClient().Complete(ctx, nil, output.LLMCompleteOptions{Model: "custom/org/Model-B"}); err != nil {
		t.Fatal(err)
	}
	if orgClient.calls != 1 || platformClient.calls != 0 {
		t.Fatalf("org calls=%d platform calls=%d", orgClient.calls, platformClient.calls)
	}
	if _, err := r.StrictRoutingClient().Complete(ctx, nil, output.LLMCompleteOptions{Model: "custom/not-declared"}); !errors.Is(err, output.ErrLLMProviderNotConfigured) {
		t.Fatalf("undeclared err=%v", err)
	}
	if platformClient.calls != 0 {
		t.Fatalf("platform fallback calls=%d", platformClient.calls)
	}
}

func TestBuildOrgClient_CustomEndpointUsesInjectableTransport(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer custom-key" {
			t.Errorf("request path=%q auth=%q", req.URL.Path, req.Header.Get("Authorization"))
		}
		if body := readRequestBody(req); !strings.Contains(body, `"model":"org/Model-B"`) {
			t.Errorf("body=%s", body)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{}}`))
	})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("sandbox cannot bind IPv4 test server: %v", err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
	server.Start()
	defer server.Close()
	r := &Registry{customHTTPClient: server.Client}
	client, err := r.BuildOrgClient(llmcredential.ProviderOpenAICompatible, "custom-key", server.URL+"/v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Complete(context.Background(), nil, output.LLMCompleteOptions{Model: "org/Model-B"}); err != nil {
		t.Fatal(err)
	}
}

func readRequestBody(req *http.Request) string {
	defer req.Body.Close()
	b, _ := io.ReadAll(req.Body)
	return string(b)
}
