// Package mediaerrs holds the sentinel errors shared by the media use
// cases so the HTTP layer can map them to status codes without importing
// each use case.
package mediaerrs

import "errors"

// ErrImageNotFound is returned when an image id resolves to no row in the
// current organization — including when it belongs to another org.
var ErrImageNotFound = errors.New("image not found")
