package microvm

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
// a digest saved by an earlier evaluation.
func (b *Builder) Resolve(ctx context.Context, fingerprint string) (string, bool, error) {
	if b.cfg.UseECR {
		_, ref, found, err := b.existsECR(ctx, fingerprint)
		return ref, found, err
	}
	tag, err := fingerprintTag(fingerprint)
	if err != nil {
		return "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, b.manifestURL(b.cfg.RegistryHost, tag), nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Accept", manifestAccept)
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("microvm resolve: %w: %w", err, output.ErrInfrastructure)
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
		return "", false, fmt.Errorf("microvm resolve: registry %s: %w", res.Status, output.ErrInfrastructure)
	}
	digest := strings.TrimSpace(res.Header.Get("Docker-Content-Digest"))
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return "", false, fmt.Errorf("microvm resolve: missing or invalid Docker-Content-Digest: %w", output.ErrInfrastructure)
	}
	return fmt.Sprintf("%s/%s@%s", b.advertisedHost(), b.repoPath(), digest), true, nil
}
