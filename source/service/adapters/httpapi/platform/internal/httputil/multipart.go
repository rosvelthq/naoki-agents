package httputil

import (
	"fmt"
	"mime/multipart"
	"net/http"
)

// DecodeMultipartFile parses a multipart request and returns the file
// uploaded under field. maxBytes caps the request body (via
// MaxBytesReader) and the amount buffered in memory before spilling to a
// temp file — it is the outer ceiling on the accepted upload; per-kind
// domain limits are enforced downstream. The caller must Close the
// returned file.
func DecodeMultipartFile(r *http.Request, field string, maxBytes int64) (multipart.File, *multipart.FileHeader, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		return nil, nil, fmt.Errorf("parse multipart form: %w", err)
	}
	file, header, err := r.FormFile(field)
	if err != nil {
		return nil, nil, fmt.Errorf("read form file %q: %w", field, err)
	}
	return file, header, nil
}
