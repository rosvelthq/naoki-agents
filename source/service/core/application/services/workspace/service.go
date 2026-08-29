package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// ErrNotFound is returned when neither the repo blob nor the database
// holds a NAOKIFILE for the requested repository.
var ErrNotFound = errors.New("naokifile: not found for repository")

// DevSkipRepoBlob is set to "1" by local E2E via -ldflags -X.
//
//	go build -ldflags '-X naokiagents/service/core/application/services/workspace.DevSkipRepoBlob=1'
var DevSkipRepoBlob string

// ResolvedFile carries the raw NAOKIFILE bytes plus the origin that produced them.
type ResolvedFile struct {
	Content          []byte
	Origin           naokifile.Origin
	SupersededOrigin *naokifile.Origin
}

// Service is the workspace module contract.
type Service interface {
	Resolve(ctx context.Context, repoID string) (*ResolvedFile, error)
}

type service struct {
	repos    output.VCSRepositoryRepository
	blobs    output.NaokifileBlobReader
	virtuals output.NaokifileRepository
}

var _ Service = (*service)(nil)

func NewService(
	repos output.VCSRepositoryRepository,
	blobs output.NaokifileBlobReader,
	virtuals output.NaokifileRepository,
) Service {
	return &service{repos: repos, blobs: blobs, virtuals: virtuals}
}

func (s *service) Resolve(ctx context.Context, repoID string) (*ResolvedFile, error) {
	if repoID == "" {
		return nil, errors.New("repo id is required")
	}

	repo, err := s.repos.GetByID(ctx, repoID)
	if err != nil {
		return nil, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return nil, ErrNotFound
	}

	var blob []byte
	var blobErr error
	if skipRepoBlob() {
		blobErr = output.ErrNaokifileBlobNotFound
	} else {
		blob, blobErr = s.blobs.Get(ctx, *repo)
	}
	if blobErr != nil && !errors.Is(blobErr, output.ErrNaokifileBlobNotFound) {
		return nil, fmt.Errorf("read repo blob: %w", blobErr)
	}
	blobFound := blobErr == nil

	if blobFound {
		resp := &ResolvedFile{Content: blob, Origin: naokifile.OriginRepoBlob}
		v, vErr := s.virtuals.GetByRepoID(ctx, repoID)
		if vErr == nil {
			_ = v
			db := naokifile.OriginDatabase
			resp.SupersededOrigin = &db
		} else if !errors.Is(vErr, output.ErrNaokifileNotFound) {
			return nil, fmt.Errorf("check virtual: %w", vErr)
		}
		return resp, nil
	}

	v, err := s.virtuals.GetByRepoID(ctx, repoID)
	if err != nil {
		if errors.Is(err, output.ErrNaokifileNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get virtual: %w", err)
	}
	if len(v.Content) == 0 {
		return nil, ErrNotFound
	}
	return &ResolvedFile{Content: v.Content, Origin: naokifile.OriginDatabase}, nil
}

func skipRepoBlob() bool {
	if DevSkipRepoBlob == "1" {
		return true
	}
	if skipRepoBlobFromEnv() {
		return true
	}
	for _, p := range []string{
		filepath.Join(os.TempDir(), "naoki_skip_repo_blob"),
		"/tmp/naoki_skip_repo_blob",
		"/private/tmp/naoki_skip_repo_blob",
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return true
		}
	}
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(filepath.Join(filepath.Dir(exe), "naoki_skip_repo_blob")); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func skipRepoBlobFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(firstEnv("INTERNAL__DEV__SKIP_REPO_BLOB"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}
