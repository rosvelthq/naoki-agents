// Package postgresql is the [output.NaokifileRepository] adapter
// backed by the retired virtual NAOKIFILE path.
package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifileRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) GetByRepoID(ctx context.Context, repoID string) (output.VirtualNaokifile, error) {
	if repoID == "" {
		return output.VirtualNaokifile{}, errors.New("repo id is required")
	}
	return output.VirtualNaokifile{}, fmt.Errorf(
		"%w: legacy virtual naokifile path retired; use revision/head repositories",
		output.ErrNaokifileNotFound,
	)
}

func (r *Repository) Upsert(ctx context.Context, repoID string, content []byte) (output.VirtualNaokifile, error) {
	if repoID == "" {
		return output.VirtualNaokifile{}, errors.New("repo id is required")
	}
	if len(content) == 0 {
		return output.VirtualNaokifile{}, errors.New("content is required")
	}
	return output.VirtualNaokifile{}, errors.New("legacy virtual naokifile path retired; use revision/head repositories")
}

func (r *Repository) MarkSuperseded(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	return errors.New("legacy virtual naokifile path retired; use revision/head repositories")
}

func (r *Repository) Delete(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	return errors.New("legacy virtual naokifile path retired; use revision/head repositories")
}
