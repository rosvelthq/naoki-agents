package interfaces

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/naokifile"
)

// ErrNaokifileNotFound is returned when neither the repo blob nor the database
// holds a NAOKIFILE for the requested repository.
var ErrNaokifileNotFound = errors.New("naokifile: not found for repository")

// ResolvedFile carries the raw NAOKIFILE bytes plus the origin that produced them.
type ResolvedFile struct {
	Content          []byte
	Origin           naokifile.Origin
	SupersededOrigin *naokifile.Origin
}

// NaokifileResolver is the workspace module contract.
type NaokifileResolver interface {
	Resolve(ctx context.Context, repoID string) (*ResolvedFile, error)
}
