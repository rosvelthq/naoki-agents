package microvm

import (
	"context"
	"os"
	"strings"
	"testing"
)

// Exists() against a real ECR registry, read-only. The unit tests cover the
// plain-registry path with an httptest stub; nothing covered the UseECR path,
// which is the one stage actually takes (wire/environments.go sets UseECR when
// the configured host contains ".dkr.ecr.").
//
//	NAOKI_ECR_LIVE_REPOSITORY=111111111111.dkr.ecr.us-east-1.amazonaws.com/naoki-stage/environments \
//	NAOKI_ECR_LIVE_TAG=<64 hex of an existing naoki-<hex> tag> \
//	AWS_PROFILE=stage AWS_REGION=us-east-1 go test -run TestExistsECR_Live -v ./...
//
// It only reads (ecr:DescribeImages). It never pushes: naoki-stage/environments
// carries a "keep last 10 images, tagStatus any" lifecycle rule and sits at the
// limit, so one extra push would expire a real image.
func TestExistsECR_Live(t *testing.T) {
	repoURL := strings.TrimSpace(os.Getenv("NAOKI_ECR_LIVE_REPOSITORY"))
	fp := strings.TrimSpace(os.Getenv("NAOKI_ECR_LIVE_TAG"))
	if repoURL == "" || fp == "" {
		t.Skip("set NAOKI_ECR_LIVE_REPOSITORY and NAOKI_ECR_LIVE_TAG to run against a real ECR")
	}
	host, repo, ok := strings.Cut(repoURL, "/")
	if !ok {
		t.Fatalf("NAOKI_ECR_LIVE_REPOSITORY must be <host>/<repo>, got %q", repoURL)
	}

	b, err := New(Config{
		NodeURL:        "http://127.0.0.1:1", // unused: Exists never calls the node
		RegistryHost:   host,
		AdvertisedHost: host,
		Repository:     repo,
		UseECR:         true,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("finds an existing tag", func(t *testing.T) {
		d, ref, found, err := b.Exists(context.Background(), fp)
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		if !found {
			t.Fatalf("tag naoki-%s not found in %s", fp, repoURL)
		}
		if !strings.HasPrefix(string(d), "sha256:") {
			t.Errorf("digest = %q, want a sha256 manifest digest", d)
		}
		if want := host + "/" + repo + "@" + string(d); ref != want {
			t.Errorf("imageRef = %q, want %q", ref, want)
		}
		t.Logf("digest=%s", d)
		t.Logf("ref=%s", ref)
	})

	t.Run("absent tag is not an error", func(t *testing.T) {
		absent := strings.Repeat("f", 64)
		d, ref, found, err := b.Exists(context.Background(), absent)
		if err != nil {
			t.Fatalf("a missing tag must report found=false, not an error: %v", err)
		}
		if found || d != "" || ref != "" {
			t.Fatalf("found=%v d=%q ref=%q, want a clean miss", found, d, ref)
		}
	})
}
