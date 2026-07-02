package image

import (
	"errors"
	"fmt"
	"strings"
)

// ValidateUpload returns nil if an upload of the given kind is
// well-formed, or a joined error listing every problem in one pass
// (mirroring naokifile.Validate). It is pure: it inspects the declared
// content type and size, not the bytes.
//
// An unknown OwnerKind is a hard error and short-circuits — there are no
// constraints to check further limits against.
func ValidateUpload(kind OwnerKind, ownerID, contentType string, size int64) error {
	c, ok := ConstraintsFor(kind)
	if !ok {
		return fmt.Errorf("unknown owner kind %q", kind)
	}

	var errs []error
	if strings.TrimSpace(ownerID) == "" {
		errs = append(errs, errors.New("owner id is required"))
	}
	if !c.AllowsContentType(contentType) {
		errs = append(errs, fmt.Errorf("content type %q is not allowed for %s (allowed: %s)",
			NormalizeContentType(contentType), kind, strings.Join(c.AllowedContentTypes, ", ")))
	}
	if size <= 0 {
		errs = append(errs, errors.New("size must be positive"))
	} else if size > c.MaxSizeBytes {
		errs = append(errs, fmt.Errorf("size %d exceeds the %d byte limit for %s", size, c.MaxSizeBytes, kind))
	}
	return errors.Join(errs...)
}
