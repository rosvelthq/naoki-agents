package localregistry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

// Resolve checks the fingerprint tag without downloading the image or trusting
// a digest saved by an earlier evaluation. This adapter publishes bare hex
// fingerprint tags; keep the same spelling as Exists and Publish.
func (b *Builder) Resolve(ctx context.Context, fingerprint string) (string, bool, error) {
	tag, err := fingerprintTagSuffix(fingerprint)
	if err != nil {
		return "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, b.manifestURL(b.pushHost(), tag), nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Accept", manifestAccept)
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("localregistry resolve: %w: %w", err, output.ErrInfrastructure)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	if res.StatusCode != http.StatusOK {
		var failure struct {
			Errors []struct {
				Code string `json:"code"`
			} `json:"errors"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&failure) == nil {
			for _, item := range failure.Errors {
				if item.Code == "MANIFEST_UNKNOWN" {
					return "", false, nil
				}
			}
		}
		return "", false, fmt.Errorf("localregistry resolve: registry %s: %w", res.Status, output.ErrInfrastructure)
	}
	digest := strings.TrimSpace(res.Header.Get("Docker-Content-Digest"))
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return "", false, fmt.Errorf("localregistry resolve: missing or invalid Docker-Content-Digest: %w", output.ErrInfrastructure)
	}
	return fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), digest), true, nil
}
