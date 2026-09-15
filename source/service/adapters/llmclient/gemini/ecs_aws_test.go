package gemini

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestHydrateAWSEnvFromECS_noopWithoutURI(t *testing.T) {
	resetECSCredCacheForTest()
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv(ecsRelURIEnv, "")
	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if awsEnvCredentialsPresent() {
		t.Fatal("expected no credentials without ECS URI")
	}
}

func TestHydrateAWSEnvFromECS_fetchesTaskRole(t *testing.T) {
	resetECSCredCacheForTest()
	exp := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/credentials" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"AccessKeyId":     "AKIATEST",
			"SecretAccessKey": "secret",
			"Token":           "session",
			"Expiration":      exp,
		})
	}))
	t.Cleanup(srv.Close)

	prev := ecsCredentialsBaseURL
	ecsCredentialsBaseURL = srv.URL
	t.Cleanup(func() { ecsCredentialsBaseURL = prev })

	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv(ecsRelURIEnv, "/v2/credentials")

	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") != "AKIATEST" {
		t.Fatalf("AccessKeyId = %q", os.Getenv("AWS_ACCESS_KEY_ID"))
	}
	if os.Getenv("AWS_SECRET_ACCESS_KEY") != "secret" {
		t.Fatalf("SecretAccessKey = %q", os.Getenv("AWS_SECRET_ACCESS_KEY"))
	}
	if os.Getenv("AWS_SESSION_TOKEN") != "session" {
		t.Fatalf("Token = %q", os.Getenv("AWS_SESSION_TOKEN"))
	}
}

func TestHydrateAWSEnvFromECS_refreshesWhenExpired(t *testing.T) {
	resetECSCredCacheForTest()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/credentials" {
			http.NotFound(w, r)
			return
		}
		n := hits.Add(1)
		exp := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
		id := "AKIATEST-1"
		if n >= 2 {
			id = "AKIATEST-2"
			exp = time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"AccessKeyId":     id,
			"SecretAccessKey": "secret",
			"Token":           "session",
			"Expiration":      exp,
		})
	}))
	t.Cleanup(srv.Close)

	prev := ecsCredentialsBaseURL
	ecsCredentialsBaseURL = srv.URL
	t.Cleanup(func() { ecsCredentialsBaseURL = prev })

	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv(ecsRelURIEnv, "/v2/credentials")

	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") != "AKIATEST-1" {
		t.Fatalf("first AccessKeyId = %q", os.Getenv("AWS_ACCESS_KEY_ID"))
	}
	if hits.Load() != 1 {
		t.Fatalf("hits after first = %d", hits.Load())
	}

	// Second call while still fresh must not re-fetch.
	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits while fresh = %d, want 1", hits.Load())
	}

	// Force "expired" by moving tracked expiry into the past (within skew window).
	ecsCredMu.Lock()
	ecsCredExpiry = time.Now().Add(-time.Minute)
	ecsCredMu.Unlock()

	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits after expiry = %d, want 2", hits.Load())
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") != "AKIATEST-2" {
		t.Fatalf("refreshed AccessKeyId = %q", os.Getenv("AWS_ACCESS_KEY_ID"))
	}
}

func TestHydrateAWSEnvFromECS_refetchesWhenExpiryUnknown(t *testing.T) {
	resetECSCredCacheForTest()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		// No Expiration field — must not pin forever.
		_ = json.NewEncoder(w).Encode(map[string]string{
			"AccessKeyId":     "AKIATEST",
			"SecretAccessKey": "secret",
			"Token":           "session",
		})
	}))
	t.Cleanup(srv.Close)

	prev := ecsCredentialsBaseURL
	ecsCredentialsBaseURL = srv.URL
	t.Cleanup(func() { ecsCredentialsBaseURL = prev })

	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv(ecsRelURIEnv, "/v2/credentials")

	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := hydrateAWSEnvFromECS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2 when Expiration missing", hits.Load())
	}
}

func TestEcsCredsStillFresh(t *testing.T) {
	now := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	ecsCredMu.Lock()
	ecsCredExpiry = now.Add(10 * time.Minute)
	ecsCredMu.Unlock()
	t.Cleanup(resetECSCredCacheForTest)

	if !ecsCredsStillFresh(now) {
		t.Fatal("expected fresh with 10m remaining")
	}
	if ecsCredsStillFresh(now.Add(6 * time.Minute)) {
		t.Fatal("expected not fresh inside 5m skew")
	}
	ecsCredMu.Lock()
	ecsCredExpiry = time.Time{}
	ecsCredMu.Unlock()
	if ecsCredsStillFresh(now) {
		t.Fatal("expected not fresh when expiry unknown")
	}
}

func TestRegionFromECSMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/task" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"AvailabilityZone": "us-east-1a"})
	}))
	t.Cleanup(srv.Close)
	t.Setenv(ecsMetaURIEnv, srv.URL)
	got := regionFromECSMetadata(context.Background())
	if got != "us-east-1" {
		t.Fatalf("region = %q", got)
	}
}
