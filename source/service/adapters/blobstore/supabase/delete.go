package supabase

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *Store) Delete(ctx context.Context, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.objectURL(key), nil)
	if err != nil {
		return fmt.Errorf("blobstore/supabase: build delete request: %w", err)
	}
	s.authorize(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("blobstore/supabase: delete request failed: %w", err)
	}
	defer resp.Body.Close()

	// Delete is idempotent: a missing object is a no-op, not an error.
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("blobstore/supabase: delete %s: unexpected status %d: %s",
			key, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
