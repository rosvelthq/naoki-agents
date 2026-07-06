package storageobject

import "time"

// ScopeKind classifies a bucket. It mirrors stg_buckets.scope_kind.
type ScopeKind string

const (
	// ScopePlatform is a platform-wide bucket named plt_{slug} (MVP: plt_public).
	ScopePlatform ScopeKind = "PLATFORM"
	// ScopeOrganization is a per-organization bucket named org_{organization_id}.
	ScopeOrganization ScopeKind = "ORGANIZATION"
)

// PlatformPublicSlug is the slug of the single MVP platform bucket.
const PlatformPublicSlug = "public"

// PlatformPublicStorageName is the physical storage name of the MVP platform
// bucket (plt_public). Account avatars must live here (D-20).
const PlatformPublicStorageName = "plt_public"

// Bucket is a physical storage bucket (Supabase Storage) catalogued in
// stg_buckets. StorageName is the string shared with storage.buckets.name.
type Bucket struct {
	ID string
	// ScopeKind is PLATFORM or ORGANIZATION.
	ScopeKind ScopeKind
	// OrganizationID is set only for ORGANIZATION buckets.
	OrganizationID string
	// Slug is set only for PLATFORM buckets (e.g. "public").
	Slug string
	// StorageName is plt_{slug} or org_{organization_id}.
	StorageName string
	CreatedAt   time.Time
}

// Object is the metadata row (stg_objects) for a stored file; the bytes live in
// Supabase Storage under (Bucket.StorageName, ObjectKey).
type Object struct {
	ID string
	// BucketID references stg_buckets.id.
	BucketID string
	// OrganizationID is empty for platform-scoped objects (e.g. account avatar),
	// set for org-scoped objects (logo, agent avatar).
	OrganizationID string
	// ObjectKey is the path relative to the bucket (e.g.
	// "avatars/{account_id}/{object_id}"). Folders are virtual prefixes (D-12).
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	Checksum    string
	// UploadedBy references idn_accounts.id; empty if the uploader was removed.
	UploadedBy string
	CreatedAt  time.Time
}

// PlatformStorageName builds the physical bucket name for a platform slug.
func PlatformStorageName(slug string) string { return "plt_" + slug }

// OrganizationStorageName builds the physical bucket name for an organization.
func OrganizationStorageName(organizationID string) string { return "org_" + organizationID }
