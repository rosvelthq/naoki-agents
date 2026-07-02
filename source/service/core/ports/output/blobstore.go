package output

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrObjectNotFound is returned by [BlobStore.SignedURL] and
// [BlobStore.Delete] when key has no stored object. Callers classify it
// as a typed gap (e.g. 404), not a crash-class failure.
var ErrObjectNotFound = errors.New("blobstore: object not found")

// BlobStore is the store of opaque binary objects. It is intentionally
// domain- and org-agnostic: it knows only keys and bytes, never
// organizations or owner kinds. Org isolation and authorization live one
// layer up, in the org-scoped [ImageRepository] and the use cases, which
// compose every key with an org prefix.
//
// The interim adapter is Supabase Storage over its REST API; the seam
// exists so an S3/CloudFront adapter can replace it without moving any
// caller. Keys are storage-relative paths ("{orgID}/{ownerKind}/{id}")
// and must not begin with a slash.
type BlobStore interface {
	// Put writes r as the object at key, overwriting any existing
	// object. size is the exact content length; contentType is stored so
	// the download response can set it. Implementations must not buffer
	// the whole object in memory when the backend supports streaming.
	Put(ctx context.Context, key string, r io.Reader, contentType string, size int64) error

	// SignedURL returns a short-lived URL that grants direct read access
	// to the object at key for ttl. Returns [ErrObjectNotFound] when no
	// object exists at key.
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)

	// Delete removes the object at key. It is idempotent: deleting a
	// missing key returns nil, not [ErrObjectNotFound].
	Delete(ctx context.Context, key string) error
}
