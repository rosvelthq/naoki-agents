// Package image is the domain of user-uploaded images (avatars, logos,
// attachments). It owns the per-owner upload constraints and the
// validation of an upload request; it knows nothing about how bytes are
// stored or how metadata is persisted — those are the BlobStore and
// ImageRepository ports.
package image

import "time"

// Image is the metadata record for one stored binary. The bytes live in
// a BlobStore under ObjectPath; this struct is what the ImageRepository
// persists, org-scoped.
type Image struct {
	ID          string
	Owner       OwnerRef
	Bucket      string
	ObjectPath  string
	ContentType string
	Size        int64

	// Checksum is reserved for content-addressed dedup; empty in the
	// MVP. Kept on the struct and column so it can be populated without
	// a migration.
	Checksum string

	UploadedBy string
	CreatedAt  time.Time
}
