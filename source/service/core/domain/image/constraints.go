package image

import "strings"

// Content types accepted for image uploads. Kept as named constants so
// the per-kind allowlists below read as intent, not string soup.
const (
	ContentTypeJPEG = "image/jpeg"
	ContentTypePNG  = "image/png"
	ContentTypeWebP = "image/webp"
	ContentTypeGIF  = "image/gif"
	ContentTypeSVG  = "image/svg+xml"
	ContentTypePDF  = "application/pdf"
)

// Constraints are the upload limits for one [OwnerKind]: the allowed
// MIME types and the maximum object size in bytes.
type Constraints struct {
	AllowedContentTypes []string
	MaxSizeBytes        int64
}

const (
	mib = 1 << 20
)

// kindConstraints is the single allowlist keyed by owner. SVG is
// deliberately excluded from every set — inline scripts make it an XSS
// vector when served back to a browser. Attachments allow PDF; avatars
// and logos are raster-only.
var kindConstraints = map[OwnerKind]Constraints{
	OwnerUserAvatar: {
		AllowedContentTypes: []string{ContentTypeJPEG, ContentTypePNG, ContentTypeWebP},
		MaxSizeBytes:        5 * mib,
	},
	OwnerOrgLogo: {
		AllowedContentTypes: []string{ContentTypeJPEG, ContentTypePNG, ContentTypeWebP},
		MaxSizeBytes:        5 * mib,
	},
	OwnerAgentImage: {
		AllowedContentTypes: []string{ContentTypeJPEG, ContentTypePNG, ContentTypeWebP},
		MaxSizeBytes:        5 * mib,
	},
	OwnerProjectAttachment: {
		AllowedContentTypes: []string{ContentTypeJPEG, ContentTypePNG, ContentTypeWebP, ContentTypeGIF, ContentTypePDF},
		MaxSizeBytes:        20 * mib,
	},
	OwnerTicketAttachment: {
		AllowedContentTypes: []string{ContentTypeJPEG, ContentTypePNG, ContentTypeWebP, ContentTypeGIF, ContentTypePDF},
		MaxSizeBytes:        20 * mib,
	},
}

// ConstraintsFor returns the constraints for kind and whether kind is a
// known owner. An unknown kind must be rejected, not defaulted.
func ConstraintsFor(kind OwnerKind) (Constraints, bool) {
	c, ok := kindConstraints[kind]
	return c, ok
}

// AllowsContentType reports whether ct (after stripping any parameters
// like "; charset=…" and normalizing case) is in the allowlist.
func (c Constraints) AllowsContentType(ct string) bool {
	ct = NormalizeContentType(ct)
	for _, allowed := range c.AllowedContentTypes {
		if ct == allowed {
			return true
		}
	}
	return false
}

// NormalizeContentType lowercases the media type and drops parameters,
// so "IMAGE/JPEG; charset=binary" matches "image/jpeg".
func NormalizeContentType(ct string) string {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.ToLower(strings.TrimSpace(ct))
}
