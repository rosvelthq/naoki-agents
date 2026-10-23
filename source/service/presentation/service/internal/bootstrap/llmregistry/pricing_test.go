package llmregistry

import (
	"context"
	"errors"
	"testing"
	"time"

	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	geminillm "naokiagents/service/adapters/llmclient/gemini"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

func TestStrictRoutingClientRequiresPricing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		catalog output.LLMPricingCatalog
		refused bool
	}{
		{"priced", fixedLimitsCatalog{}, false},
		{"missing", fixedLimitsCatalog{err: appvars.ErrCatalogMiss}, true},
		{"inactive", fixedLimitsCatalog{err: appvars.ErrCatalogInactive}, true},
		{"ambiguous", fixedLimitsCatalog{err: appvars.ErrCatalogAmbiguous}, true},
		{"unavailable", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &byokTestClient{}
			r := &Registry{pricing: tc.catalog, byName: map[string]output.LLMClient{"deepseek": adapter}}
			router := r.StrictRoutingClient()
			ctx := context.Background()
			preflight := router.PreflightModel(ctx, "deepseek/deepseek-v4.1-flash-maas")
			_, complete := router.Complete(ctx, nil, output.LLMCompleteOptions{Model: "deepseek/deepseek-v4.1-flash-maas"})
			_, send := router.SendMessage(ctx, nil, nil, output.LLMSendOptions{Model: "deepseek/deepseek-v4.1-flash-maas"})
			for _, err := range []error{preflight, complete, send} {
				if tc.refused {
					if !errors.Is(err, appvars.ErrModelNotPriced) {
						t.Fatalf("err=%v", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
			}
			want := 2
			if tc.refused {
				want = 0
			}
			if adapter.calls != want {
				t.Fatalf("adapter calls=%d want=%d", adapter.calls, want)
			}
		})
	}
}

func TestStrictRoutingClientUnpricedBYOK(t *testing.T) {
	credential := &llmcredential.Credential{ID: "cred", Provider: llmcredential.ProviderOpenAI, Status: llmcredential.StatusActive}
	org, platform := &byokTestClient{}, &byokTestClient{}
	r := cachedBYOKRegistry(org, platform, &byokTestRepo{credential: credential})
	r.pricing = fixedLimitsCatalog{err: appvars.ErrCatalogMiss}
	router := r.StrictRoutingClient()
	ctx := input.WithContextOrganizationID(context.Background(), "org")
	if err := router.PreflightModel(ctx, "openai/unlisted-model"); err != nil {
		t.Fatal(err)
	}
	complete, err := router.Complete(ctx, nil, output.LLMCompleteOptions{Model: "openai/unlisted-model"})
	if err != nil {
		t.Fatal(err)
	}
	send, err := router.SendMessage(ctx, nil, nil, output.LLMSendOptions{Model: "openai/unlisted-model"})
	if err != nil {
		t.Fatal(err)
	}
	if org.calls != 2 || platform.calls != 0 || complete.Usage.CredentialSource != output.CredentialSourceOrg || send.Usage.CredentialSource != output.CredentialSourceOrg {
		t.Fatalf("org=%d platform=%d", org.calls, platform.calls)
	}
	// Merely configuring BYOK support is not an exemption for platform requests.
	if err := router.PreflightModel(context.Background(), "openai/unlisted-model"); !errors.Is(err, appvars.ErrModelNotPriced) {
		t.Fatalf("platform preflight err=%v", err)
	}
}

func TestStrictRoutingClientChecksLiveModelAndPricing(t *testing.T) {
	now := time.Now().UTC()
	catalog := appvars.NewRegistry()
	data := appvars.SnapshotData{
		Models:      []appvars.LLMModel{{ID: "m", Provider: "deepseek", Key: "MAAS", Model: "deepseek-v4.1-flash-maas", Release: "4.1", MaxTokenCapacity: 1000000, SoftCapacityLimitPercentage: 75, PublishedAt: now.Add(-time.Hour)}},
		Conversions: []appvars.USDConversion{{ID: "fx", Currency: "USD", ConversionRateScaled: 1000000, ScaleFactor: 1000000, EffectiveFrom: now.Add(-time.Hour)}},
		Credits:     []appvars.USDCredit{{ID: "credit", USDPerCreditScaled: 100000, ScaleFactor: 1000000, EffectiveFrom: now.Add(-time.Hour)}},
	}
	if err := catalog.Replace(data); err != nil {
		t.Fatal(err)
	}
	adapter := &byokTestClient{}
	router := (&Registry{pricing: catalog, byName: map[string]output.LLMClient{"VERTEX": adapter}}).StrictRoutingClient()
	if err := router.PreflightModel(context.Background(), "VERTEX/deepseek-v4.1-flash-maas"); !errors.Is(err, appvars.ErrModelNotPriced) {
		t.Fatalf("missing pricing: %v", err)
	}
	data.Pricings = []appvars.LLMModelPricing{{ID: "price", ModelID: "m", Tier: "OFF_PEAK", Currency: "USD", CPMICHScaled: 30000, CPMICMScaled: 300000, CPMOutScaled: 1200000, ScaleFactor: 1000000, EffectiveFrom: now.Add(-time.Hour)}}
	if err := catalog.Replace(data); err != nil {
		t.Fatal(err)
	}
	if err := router.PreflightModel(context.Background(), "VERTEX/deepseek-v4.1-flash-maas"); err != nil {
		t.Fatal(err)
	}
	retired := now.Add(-time.Minute)
	data.Models[0].RetiredAt = &retired
	if err := catalog.Replace(data); err != nil {
		t.Fatal(err)
	}
	if _, err := router.Complete(context.Background(), nil, output.LLMCompleteOptions{Model: "VERTEX/deepseek-v4.1-flash-maas"}); !errors.Is(err, appvars.ErrModelNotPriced) {
		t.Fatalf("retired model: %v", err)
	}
	if adapter.calls != 0 {
		t.Fatalf("adapter calls=%d", adapter.calls)
	}
}

type vertexTestTokenSource struct{}

func (vertexTestTokenSource) Token() (*geminillm.Token, error) {
	return &geminillm.Token{AccessToken: "fake-token"}, nil
}

func TestRegistryDeepSeekVertexConnection(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "connection"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("EXTERNALS__LLMS_ENUM", "")
			t.Setenv("EXTERNALS__LLMS__DEEPSEEK__API_KEY", "")
			t.Setenv("EXTERNALS__DEEPSEEK__API_KEY", "")
			prefix := "EXTERNALS__LLMS__DEEPSEEK__"
			if legacy {
				prefix = "EXTERNALS__DEEPSEEK__"
			} else {
				t.Setenv("EXTERNALS__LLMS_ENUM", "DEEPSEEK")
				t.Setenv(prefix+"ADAPTER", "deepseek")
			}
			t.Setenv(prefix+"PROJECT", "project")
			t.Setenv(prefix+"LOCATION", "global")
			t.Setenv(prefix+"MODEL", "deepseek-v4.1-flash-maas")
			factories := 0
			r := &Registry{pricing: fixedLimitsCatalog{contextWindow: 750000}, googleTokenSource: func(context.Context) (geminillm.TokenSource, error) { factories++; return vertexTestTokenSource{}, nil }}
			r.ReloadFromEnv()
			route := "DEEPSEEK"
			if legacy {
				route = "deepseek"
			}
			client, ok := r.ClientIfConfigured(route)
			if !ok {
				t.Fatal("Vertex DeepSeek was not registered")
			}
			wrapped, ok := client.(catalogLimitsClient)
			if !ok {
				t.Fatalf("client=%T", client)
			}
			if _, ok := wrapped.LLMClient.(*deepseekllm.Client); !ok {
				t.Fatalf("adapter=%T", wrapped.LLMClient)
			}
			if factories != 1 {
				t.Fatalf("ADC factories=%d", factories)
			}
			if got := client.ModelLimits("deepseek-v4.1-flash-maas").ContextWindow; got != 750000 {
				t.Fatalf("limits=%d", got)
			}
			if err := r.StrictRoutingClient().PreflightModel(context.Background(), route+"/deepseek-v4.1-flash-maas"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
