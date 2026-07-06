// Package storageobject holds the domain constraints for stored objects —
// the MIME allowlist and size limits enforced before an object's bytes reach
// the ObjectStore. Infra naming (tables, ports, service) uses the stg_ /
// ObjectStore / objectstorage vocabulary; this package owns only the pure
// business rules (D-24).
package storageobject

import (
	"errors"
	"fmt"
	"strings"
)

// MaxImageSizeBytes is the per-object ceiling for single-file image uploads
// (account avatar, org logo, agent avatar) in the MVP: 5 MiB (D-21).
const MaxImageSizeBytes int64 = 5 << 20

// Canonical image content types accepted in the MVP (D-21).
const (
	ContentTypeJPEG = "image/jpeg"
	ContentTypePNG  = "image/png"
	ContentTypeWebP = "image/webp"
)

// allowedImageContentTypes is the MVP raster allowlist. PDFs and documents are
// a later epic.
var allowedImageContentTypes = map[string]struct{}{
	ContentTypeJPEG: {},
	ContentTypePNG:  {},
	ContentTypeWebP: {},
}

var (
	// ErrBucketNotFound is returned when a bucket lookup finds no row.
	ErrBucketNotFound = errors.New("storage bucket not found")
	// ErrObjectNotFound is returned when an object lookup finds no row.
	ErrObjectNotFound = errors.New("storage object not found")
	// ErrEmptyContent is returned when an upload carries no bytes.
	ErrEmptyContent = errors.New("object content is empty")
	// ErrUnsupportedContentType is returned when the content type is outside
	// the MVP image allowlist.
	ErrUnsupportedContentType = errors.New("unsupported object content type")
	// ErrTooLarge is returned when the object exceeds MaxImageSizeBytes.
	ErrTooLarge = errors.New("object exceeds maximum allowed size")
	// ErrAvatarBucketMismatch is returned when an account avatar would point at
	// an object outside the platform public bucket (D-20).
	ErrAvatarBucketMismatch = errors.New("account avatar object must live in the platform public bucket")
	// ErrMissingActor is returned when a mutation lacks the acting account id.
	ErrMissingActor = errors.New("acting account id is required")
)

// NormalizeContentType lowercases the media type and drops any parameters
// (e.g. "image/jpeg; charset=binary" → "image/jpeg"), so allowlist checks are
// robust to header formatting.
func NormalizeContentType(contentType string) string {
	if i := strings.IndexByte(contentType, ';'); i >= 0 {
		contentType = contentType[:i]
	}
	return strings.ToLower(strings.TrimSpace(contentType))
}

// IsAllowedImageContentType reports whether contentType (after normalization)
// is in the MVP image allowlist.
func IsAllowedImageContentType(contentType string) bool {
	_, ok := allowedImageContentTypes[NormalizeContentType(contentType)]
	return ok
}

// ValidateImageUpload checks a single-file image upload against the MVP
// constraints before it is handed to objectstorage.Store. It is pure and
// cheap: use cases call it prior to any I/O so oversized or disallowed
// uploads never reach the ObjectStore.
func ValidateImageUpload(contentType string, sizeBytes int64) error {
	if sizeBytes <= 0 {
		return ErrEmptyContent
	}
	if !IsAllowedImageContentType(contentType) {
		return fmt.Errorf("%w: %q (allowed: %s, %s, %s)",
			ErrUnsupportedContentType, NormalizeContentType(contentType),
			ContentTypeJPEG, ContentTypePNG, ContentTypeWebP)
	}
	if sizeBytes > MaxImageSizeBytes {
		return fmt.Errorf("%w: %d bytes (max %d)", ErrTooLarge, sizeBytes, MaxImageSizeBytes)
	}
	return nil
}
