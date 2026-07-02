package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

type signRequest struct {
	ExpiresIn int `json:"expiresIn"`
}

type signResponse struct {
	// SignedURL is storage-relative, e.g.
	// "/object/sign/media/{key}?token=…". The caller-facing URL is
	// baseURL + storagePrefix + SignedURL.
	SignedURL string `json:"signedURL"`
}

func (s *Store) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	body, err := json.Marshal(signRequest{ExpiresIn: int(ttl.Seconds())})
	if err != nil {
		return "", fmt.Errorf("blobstore/supabase: marshal sign request: %w", err)
	}

	url := s.baseURL + storagePrefix + "/object/sign/" + s.bucket + "/" + strings.TrimLeft(key, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("blobstore/supabase: build sign request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.authorize(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("blobstore/supabase: sign request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", output.ErrObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("blobstore/supabase: sign %s: unexpected status %d: %s",
			key, resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var out signResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("blobstore/supabase: decode sign response: %w", err)
	}
	if out.SignedURL == "" {
		return "", fmt.Errorf("blobstore/supabase: sign %s: empty signed URL", key)
	}
	return s.baseURL + storagePrefix + out.SignedURL, nil
}
