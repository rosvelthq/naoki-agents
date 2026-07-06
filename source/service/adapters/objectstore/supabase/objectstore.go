// Package supabase implements output.ObjectStore over the Supabase Storage
// REST API. Buckets are private; reads are served through short-lived signed
// URLs (D-27). EnsureBucket is idempotent create-if-not-exists (D-28).
package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

const (
	storageAPIPrefix = "/storage/v1"
	defaultTimeout   = 30 * time.Second
)

// ObjectStore talks to Supabase Storage with the service (secret) key.
type ObjectStore struct {
	baseURL    string // {supabaseURL}/storage/v1
	secretKey  string
	httpClient *http.Client
}

var _ output.ObjectStore = (*ObjectStore)(nil)

// Config carries the Supabase connection settings. SecretKey is the service
// role key: object storage runs server-side with full access and gates reads by
// minting signed URLs.
type Config struct {
	SupabaseURL string
	SecretKey   string
}

func New(cfg Config) (*ObjectStore, error) {
	if strings.TrimSpace(cfg.SupabaseURL) == "" {
		return nil, fmt.Errorf("objectstore/supabase: SupabaseURL is required")
	}
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, fmt.Errorf("objectstore/supabase: SecretKey is required")
	}
	return &ObjectStore{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.SupabaseURL), "/") + storageAPIPrefix,
		secretKey:  strings.TrimSpace(cfg.SecretKey),
		httpClient: &http.Client{Timeout: defaultTimeout},
	}, nil
}

func (s *ObjectStore) auth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+s.secretKey)
	req.Header.Set("apikey", s.secretKey)
}

// escapeKey escapes each path segment while preserving the "/" separators that
// form the object_key's virtual folders (avatars/{id}/{obj}).
func escapeKey(objectKey string) string {
	segs := strings.Split(objectKey, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return strings.Join(segs, "/")
}

// EnsureBucket creates the bucket if missing. It is idempotent: an existing
// bucket (either found up front or reported as a conflict on create) is a
// success. Any other failure is returned so uploads fail loudly (D-28).
func (s *ObjectStore) EnsureBucket(ctx context.Context, storageName string) error {
	exists, err := s.bucketExists(ctx, storageName)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	body, err := json.Marshal(map[string]any{
		"id":     storageName,
		"name":   storageName,
		"public": false,
	})
	if err != nil {
		return fmt.Errorf("objectstore/supabase: marshal create bucket: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/bucket", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("objectstore/supabase: build create bucket request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("objectstore/supabase: create bucket %q: %w", storageName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	// A concurrent creator may have won the race — treat "already exists" as ok.
	if resp.StatusCode == http.StatusConflict {
		return nil
	}
	return unexpected(resp, fmt.Sprintf("create bucket %q", storageName))
}

func (s *ObjectStore) bucketExists(ctx context.Context, storageName string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/bucket/"+url.PathEscape(storageName), nil)
	if err != nil {
		return false, fmt.Errorf("objectstore/supabase: build get bucket request: %w", err)
	}
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("objectstore/supabase: get bucket %q: %w", storageName, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return true, nil
	case resp.StatusCode == http.StatusNotFound:
		return false, nil
	default:
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if isBucketNotFoundResponse(resp.StatusCode, raw) {
			return false, nil
		}
		return false, unexpectedBody(resp.StatusCode, raw, fmt.Sprintf("get bucket %q", storageName))
	}
}

// Store uploads content to (storageName, objectKey) with upsert semantics so
// re-uploading the same key overwrites.
func (s *ObjectStore) Store(ctx context.Context, storageName, objectKey, contentType string, content io.Reader, size int64) error {
	uploadURL := s.baseURL + "/object/" + url.PathEscape(storageName) + "/" + escapeKey(objectKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, content)
	if err != nil {
		return fmt.Errorf("objectstore/supabase: build upload request: %w", err)
	}
	if size > 0 {
		req.ContentLength = size
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "true")
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("objectstore/supabase: upload %q/%q: %w", storageName, objectKey, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return unexpected(resp, fmt.Sprintf("upload %q/%q", storageName, objectKey))
	}
	return nil
}

type signResponse struct {
	SignedURL string `json:"signedURL"`
}

// SignedURL returns an absolute, short-lived signed URL to the object.
func (s *ObjectStore) SignedURL(ctx context.Context, storageName, objectKey string, ttl time.Duration) (string, error) {
	expiresIn := int(ttl.Seconds())
	if expiresIn <= 0 {
		expiresIn = 1
	}
	body, err := json.Marshal(map[string]any{"expiresIn": expiresIn})
	if err != nil {
		return "", fmt.Errorf("objectstore/supabase: marshal sign request: %w", err)
	}

	signURL := s.baseURL + "/object/sign/" + url.PathEscape(storageName) + "/" + escapeKey(objectKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, signURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("objectstore/supabase: build sign request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("objectstore/supabase: sign %q/%q: %w", storageName, objectKey, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", unexpected(resp, fmt.Sprintf("sign %q/%q", storageName, objectKey))
	}

	var parsed signResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("objectstore/supabase: decode sign response: %w", err)
	}
	if parsed.SignedURL == "" {
		return "", fmt.Errorf("objectstore/supabase: sign %q/%q: empty signed URL", storageName, objectKey)
	}
	// The API returns a path relative to /storage/v1 (e.g. "/object/sign/...").
	return s.baseURL + "/" + strings.TrimLeft(parsed.SignedURL, "/"), nil
}

// Remove deletes the object bytes. A missing object is not an error so the
// reaper can call Remove idempotently.
func (s *ObjectStore) Remove(ctx context.Context, storageName, objectKey string) error {
	delURL := s.baseURL + "/object/" + url.PathEscape(storageName) + "/" + escapeKey(objectKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, delURL, nil)
	if err != nil {
		return fmt.Errorf("objectstore/supabase: build delete request: %w", err)
	}
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("objectstore/supabase: delete %q/%q: %w", storageName, objectKey, err)
	}
	defer resp.Body.Close()

	if (resp.StatusCode >= 200 && resp.StatusCode < 300) || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return unexpected(resp, fmt.Sprintf("delete %q/%q", storageName, objectKey))
}

type bucketListEntry struct {
	Name string `json:"name"`
}

// ListBuckets returns the storage names of every bucket in the project.
func (s *ObjectStore) ListBuckets(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/bucket", nil)
	if err != nil {
		return nil, fmt.Errorf("objectstore/supabase: build list buckets request: %w", err)
	}
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("objectstore/supabase: list buckets: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, unexpected(resp, "list buckets")
	}

	var entries []bucketListEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, fmt.Errorf("objectstore/supabase: decode list buckets: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names, nil
}

// listPageSize caps how many entries the Storage list endpoint returns per call;
// List pages through with offset until a short page signals the end.
const listPageSize = 100

type objectListEntry struct {
	Name string `json:"name"`
	// ID is null for virtual folders and set for actual objects.
	ID        *string `json:"id"`
	UpdatedAt string  `json:"updated_at"`
	CreatedAt string  `json:"created_at"`
}

// List returns every object under prefix, recursively descending virtual
// folders. The Storage list endpoint is not recursive, so folders (entries with
// a null id) are walked one level at a time.
func (s *ObjectStore) List(ctx context.Context, storageName, prefix string) ([]output.StoredObject, error) {
	var out []output.StoredObject
	if err := s.listInto(ctx, storageName, prefix, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *ObjectStore) listInto(ctx context.Context, storageName, prefix string, out *[]output.StoredObject) error {
	for offset := 0; ; offset += listPageSize {
		entries, err := s.listPage(ctx, storageName, prefix, offset)
		if err != nil {
			return err
		}
		for _, e := range entries {
			key := prefix + e.Name
			if e.ID == nil {
				// Virtual folder: descend into it.
				if err := s.listInto(ctx, storageName, key+"/", out); err != nil {
					return err
				}
				continue
			}
			*out = append(*out, output.StoredObject{Key: key, UpdatedAt: parseStorageTime(e.UpdatedAt, e.CreatedAt)})
		}
		if len(entries) < listPageSize {
			return nil
		}
	}
}

func (s *ObjectStore) listPage(ctx context.Context, storageName, prefix string, offset int) ([]objectListEntry, error) {
	body, err := json.Marshal(map[string]any{
		"prefix": prefix,
		"limit":  listPageSize,
		"offset": offset,
	})
	if err != nil {
		return nil, fmt.Errorf("objectstore/supabase: marshal list request: %w", err)
	}

	listURL := s.baseURL + "/object/list/" + url.PathEscape(storageName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, listURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("objectstore/supabase: build list request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.auth(req)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("objectstore/supabase: list %q/%q: %w", storageName, prefix, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, unexpected(resp, fmt.Sprintf("list %q/%q", storageName, prefix))
	}

	var entries []objectListEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, fmt.Errorf("objectstore/supabase: decode list response: %w", err)
	}
	return entries, nil
}

// parseStorageTime prefers updated_at, falling back to created_at. An
// unparseable value yields the zero time, which the reaper treats as old — safe
// because a live object always has a matching stg_objects row anyway.
func parseStorageTime(updatedAt, createdAt string) time.Time {
	for _, raw := range []string{updatedAt, createdAt} {
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

func unexpected(resp *http.Response, op string) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return unexpectedBody(resp.StatusCode, raw, op)
}

func unexpectedBody(statusCode int, raw []byte, op string) error {
	return fmt.Errorf("objectstore/supabase: %s: unexpected status %d: %s",
		op, statusCode, strings.TrimSpace(string(raw)))
}

func isBucketNotFoundResponse(statusCode int, raw []byte) bool {
	if statusCode == http.StatusNotFound {
		return true
	}
	if statusCode != http.StatusBadRequest {
		return false
	}
	var parsed struct {
		StatusCode string `json:"statusCode"`
		Error      string `json:"error"`
		Message    string `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false
	}
	return parsed.StatusCode == "404" &&
		(strings.EqualFold(parsed.Error, "Bucket not found") ||
			strings.EqualFold(parsed.Message, "Bucket not found"))
}
