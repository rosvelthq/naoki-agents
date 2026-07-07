// Package storageobject holds the domain constraints for stored objects —
// the MIME allowlist and size limits enforced before an object's bytes reach
// the ObjectStore. Infra naming (tables, ports, service) uses the stg_ /
// ObjectStore / objectstorage vocabulary; this package owns only the pure
// business rules (D-24).
package storageobject

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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
	// ErrUndecodableImage is returned when the uploaded bytes do not begin with
	// a recognized JPEG/PNG/WebP signature, i.e. the payload is not a real image
	// regardless of what its Content-Type header claims.
	ErrUndecodableImage = errors.New("object bytes are not a decodable JPEG, PNG, or WebP")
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

// Magic-number prefixes for the MVP raster formats. Matching the leading bytes
// is the same cheap technique the standard library's http.DetectContentType
// uses; it is enough to reject a payload that merely lies about its
// Content-Type header without paying for a full pixel decode.
var (
	magicJPEG = []byte{0xFF, 0xD8, 0xFF}
	magicPNG  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
)

// SniffImageContentType inspects the leading bytes of data and returns the
// canonical content type when they carry a recognized JPEG, PNG, or WebP
// signature. The second result is false when the bytes match none of them.
func SniffImageContentType(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, magicJPEG):
		return ContentTypeJPEG, true
	case bytes.HasPrefix(data, magicPNG):
		return ContentTypePNG, true
	// WebP is a RIFF container: "RIFF" <4-byte size> "WEBP".
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ContentTypeWebP, true
	}
	return "", false
}

// ValidateImageBytes verifies that data actually begins with a JPEG, PNG, or
// WebP signature. It exists because a Content-Type header is attacker-supplied
// on a user upload path: ValidateImageUpload trusts the header, this checks the
// payload. Callers run it before the bytes reach the ObjectStore.
func ValidateImageBytes(data []byte) error {
	if len(data) == 0 {
		return ErrEmptyContent
	}
	if _, ok := SniffImageContentType(data); !ok {
		return ErrUndecodableImage
	}
	return nil
}

// ReadValidatedImage buffers r (capped at MaxImageSizeBytes) and verifies the
// bytes are a real JPEG/PNG/WebP via ValidateImageBytes. It returns the
// buffered bytes so the caller can hand them to the ObjectStore without
// re-reading the stream. Use it in upload use cases as the byte-level companion
// to ValidateImageUpload (which only checks the declared header and size).
func ReadValidatedImage(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, ErrEmptyContent
	}
	// Read one byte past the ceiling so an over-limit payload is detectable.
	data, err := io.ReadAll(io.LimitReader(r, MaxImageSizeBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image bytes: %w", err)
	}
	if int64(len(data)) > MaxImageSizeBytes {
		return nil, fmt.Errorf("%w: exceeds %d bytes", ErrTooLarge, MaxImageSizeBytes)
	}
	if err := ValidateImageBytes(data); err != nil {
		return nil, err
	}
	return data, nil
}
