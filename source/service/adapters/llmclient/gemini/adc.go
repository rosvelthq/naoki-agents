package gemini

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const cloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"

// credentialsJSONEnv is the Secrets Manager → ECS secret name that holds the
// Workload Identity Federation credential configuration JSON (no SA private key).
// Prefer this over a file path on ECS (SM injects secrets as env values).
const credentialsJSONEnv = "GOOGLE_APPLICATION_CREDENTIALS_JSON"

type oauth2TokenSource struct {
	inner oauth2.TokenSource
}

func (s oauth2TokenSource) Token() (*Token, error) {
	tok, err := s.inner.Token()
	if err != nil {
		return nil, err
	}
	if tok == nil {
		return nil, fmt.Errorf("nil token")
	}
	return &Token{AccessToken: tok.AccessToken}, nil
}

// ecsHydratingTokenSource refreshes AWS_* from the ECS task-role endpoint
// before each Google token exchange (WIF --aws JSON still points at EC2 IMDS).
type ecsHydratingTokenSource struct {
	inner oauth2.TokenSource
}

func (s ecsHydratingTokenSource) Token() (*oauth2.Token, error) {
	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		return nil, fmt.Errorf("ecs aws hydrate: %w", err)
	}
	return s.inner.Token()
}

// NewADCTokenSource shares ADC / WIF / ECS authentication with Vertex MaaS adapters.
func NewADCTokenSource(ctx context.Context) (TokenSource, error) {
	// OAuth token sources retain their construction context, not the model
	// request context. Bound refresh HTTP calls even when constructed at startup.
	ctx = withADCHTTPTimeout(ctx)
	if raw := strings.TrimSpace(os.Getenv(credentialsJSONEnv)); raw != "" {
		ts, err := tokenSourceFromCredentialsJSON(ctx, []byte(raw))
		if err != nil {
			return nil, fmt.Errorf("gemini: regional ADC from %s: %w", credentialsJSONEnv, err)
		}
		return ts, nil
	}
	ts, err := google.DefaultTokenSource(ctx, cloudPlatformScope)
	if err != nil {
		return nil, err
	}
	return oauth2TokenSource{inner: ts}, nil
}

func withADCHTTPTimeout(ctx context.Context) context.Context {
	client := http.DefaultClient
	if configured, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok && configured != nil {
		client = configured
	}
	bounded := *client
	if bounded.Timeout <= 0 || bounded.Timeout > 30*time.Second {
		bounded.Timeout = 30 * time.Second
	}
	return context.WithValue(ctx, oauth2.HTTPClient, &bounded)
}

func tokenSourceFromCredentialsJSON(ctx context.Context, jsonData []byte) (TokenSource, error) {
	if err := hydrateAWSEnvFromECS(ctx); err != nil {
		return nil, fmt.Errorf("ecs aws hydrate: %w", err)
	}
	// WIF JSON from Secrets Manager is always external_account (no SA key).
	creds, err := google.CredentialsFromJSONWithType(ctx, jsonData, google.ExternalAccount, cloudPlatformScope)
	if err != nil {
		return nil, err
	}
	if creds == nil || creds.TokenSource == nil {
		return nil, fmt.Errorf("nil credentials token source")
	}
	inner := oauth2.TokenSource(creds.TokenSource)
	if strings.TrimSpace(os.Getenv(ecsRelURIEnv)) != "" {
		inner = ecsHydratingTokenSource{inner: inner}
	}
	return oauth2TokenSource{inner: inner}, nil
}
