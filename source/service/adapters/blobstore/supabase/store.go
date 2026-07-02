// Package supabase implements [output.BlobStore] over the Supabase
// Storage REST API. There is no official Go client, so requests are
// built by hand against /storage/v1/object/… with the service-role
// secret key — the same approach as authprovider/supabase and
// broadcastpublisher/supabase.
//
// This adapter is the technology seam the plan calls out: an S3 /
// CloudFront (or localfs) sibling implements the same port and callers
// do not move.
package supabase

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

const (
	storagePrefix  = "/storage/v1"
	defaultTimeout = 30 * time.Second
)

// Store is a single-bucket handle to Supabase Storage. The bucket is
// fixed at construction (MEDIA_BUCKET); keys are paths within it.
type Store struct {
	baseURL    string
	bucket     string
	secretKey  string
	httpClient *http.Client
}

var _ output.BlobStore = (*Store)(nil)

type Config struct {
	SupabaseURL string
	Bucket      string
	SecretKey   string
}

func New(cfg Config) (*Store, error) {
	if strings.TrimSpace(cfg.SupabaseURL) == "" {
		return nil, fmt.Errorf("blobstore/supabase: SupabaseURL is required")
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, fmt.Errorf("blobstore/supabase: Bucket is required")
	}
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, fmt.Errorf("blobstore/supabase: SecretKey is required")
	}
	return &Store{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.SupabaseURL), "/"),
		bucket:     strings.TrimSpace(cfg.Bucket),
		secretKey:  strings.TrimSpace(cfg.SecretKey),
		httpClient: &http.Client{Timeout: defaultTimeout},
	}, nil
}

// objectURL builds the REST URL for direct object operations (PUT,
// DELETE) on key within the bucket.
func (s *Store) objectURL(key string) string {
	return s.baseURL + storagePrefix + "/object/" + s.bucket + "/" + strings.TrimLeft(key, "/")
}

// authorize sets the service-role headers every Storage request needs.
func (s *Store) authorize(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+s.secretKey)
	req.Header.Set("apikey", s.secretKey)
}
