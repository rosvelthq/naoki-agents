package supabase

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *Store) Put(ctx context.Context, key string, r io.Reader, contentType string, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.objectURL(key), r)
	if err != nil {
		return fmt.Errorf("blobstore/supabase: build put request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	// x-upsert lets a re-upload to the same key overwrite rather than 409.
	req.Header.Set("x-upsert", "true")
	if size > 0 {
		req.ContentLength = size
	}
	s.authorize(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("blobstore/supabase: put request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("blobstore/supabase: put %s: unexpected status %d: %s",
			key, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
