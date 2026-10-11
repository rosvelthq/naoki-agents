package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// ECS Fargate / EC2 launch type injects relative credentials URI; the Google
// WIF --aws cred-config hardcodes EC2 IMDS (169.254.169.254), which fails on
// Fargate. golang.org/x/oauth2 externalaccount prefers AWS_* env vars when set
// (Google-documented bypass when IMDS is unavailable) — hydrate from the ECS
// credential endpoint and refresh before Expiration so long-lived tasks keep
// federating.
const (
	ecsRelURIEnv  = "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"
	ecsMetaURIEnv = "ECS_CONTAINER_METADATA_URI_V4"

	// Refresh skew: re-fetch before the task-role session actually expires.
	ecsCredRefreshSkew = 5 * time.Minute
)

// Overridable for tests.
var ecsCredentialsBaseURL = "http://169.254.170.2"

var (
	ecsCredMu     sync.Mutex
	ecsCredExpiry time.Time // zero = not hydrated by us / unknown expiry
)

type ecsTaskCredentials struct {
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
	Expiration      string `json:"Expiration"`
}

func hydrateAWSEnvFromECS(ctx context.Context) error {
	rel := strings.TrimSpace(os.Getenv(ecsRelURIEnv))
	if rel == "" {
		return nil
	}

	ecsCredMu.Lock()
	defer ecsCredMu.Unlock()

	if awsEnvCredentialsPresent() && ecsCredsStillFresh(time.Now()) {
		ensureAWSRegion(ctx)
		return nil
	}

	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ecsCredentialsBaseURL+rel, nil)
	if err != nil {
		return fmt.Errorf("ecs credentials request: %w", err)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("ecs credentials fetch: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("ecs credentials read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ecs credentials status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var creds ecsTaskCredentials
	if err := json.Unmarshal(body, &creds); err != nil {
		return fmt.Errorf("ecs credentials json: %w", err)
	}
	if creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
		return fmt.Errorf("ecs credentials missing AccessKeyId/SecretAccessKey")
	}
	_ = os.Setenv("AWS_ACCESS_KEY_ID", creds.AccessKeyID)
	_ = os.Setenv("AWS_SECRET_ACCESS_KEY", creds.SecretAccessKey)
	if creds.Token != "" {
		_ = os.Setenv("AWS_SESSION_TOKEN", creds.Token)
	} else {
		_ = os.Unsetenv("AWS_SESSION_TOKEN")
	}
	ecsCredExpiry = parseECSCredentialExpiration(creds.Expiration)
	ensureAWSRegion(ctx)
	return nil
}

// ecsCredsStillFresh reports whether the last ECS hydrate is still usable.
// Unknown expiry (zero) is never "fresh" once we are on the ECS path — force
// a re-fetch so we do not pin forever to the first AWS_* set.
func ecsCredsStillFresh(now time.Time) bool {
	if ecsCredExpiry.IsZero() {
		return false
	}
	return now.Before(ecsCredExpiry.Add(-ecsCredRefreshSkew))
}

func parseECSCredentialExpiration(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		// ECS usually sends Expiration; if missing, force refresh next call
		// by leaving zero — callers treat zero as not fresh.
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

func awsEnvCredentialsPresent() bool {
	return strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")) != "" &&
		strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")) != ""
}

func ensureAWSRegion(ctx context.Context) {
	if strings.TrimSpace(os.Getenv("AWS_REGION")) != "" || strings.TrimSpace(os.Getenv("AWS_DEFAULT_REGION")) != "" {
		return
	}
	if region := regionFromECSMetadata(ctx); region != "" {
		_ = os.Setenv("AWS_REGION", region)
		return
	}
	_ = os.Setenv("AWS_REGION", "us-east-1")
}

func regionFromECSMetadata(ctx context.Context) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(ecsMetaURIEnv)), "/")
	if base == "" {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/task", nil)
	if err != nil {
		return ""
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	var meta struct {
		AvailabilityZone string `json:"AvailabilityZone"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return ""
	}
	az := strings.TrimSpace(meta.AvailabilityZone)
	if len(az) < 2 {
		return ""
	}
	// us-east-1a → us-east-1
	return az[:len(az)-1]
}

// resetECSCredCacheForTest clears hydrate state between tests.
func resetECSCredCacheForTest() {
	ecsCredMu.Lock()
	defer ecsCredMu.Unlock()
	ecsCredExpiry = time.Time{}
}
