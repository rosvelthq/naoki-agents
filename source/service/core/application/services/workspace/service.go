package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// SourcePin selects which origin ResolveWith prefers when both blob and
// draft exist. Empty pin keeps historical blob-over-draft precedence.
type SourcePin struct {
	// PreferDraft forces the database draft when present, so a repaired
	// draft can be evaluated even if the committed blob is broken.
	PreferDraft bool

	// OrganizationID and ProjectID allow PreferDraft to resolve the S1
	// immutable head/revision model. They are required for that path because
	// revisions are project-scoped; the legacy virtual-draft fallback remains
	// available to old callers that only know a repository ID.
	OrganizationID string
	ProjectID      string
}

// ResolvedFile carries the raw NAOKIFILE bytes plus the origin that produced them.
type ResolvedFile struct {
	Content          []byte
	Origin           naokifile.Origin
	SupersededOrigin *naokifile.Origin

	// Branch / CommitSHA / ContentHash identify a REPO_BLOB source.
	// Empty when Origin is database (draft has no VCS tip identity yet).
	Branch      string
	CommitSHA   string
	ContentHash string
}

// Service is the workspace module contract.
type Service interface {
	Resolve(ctx context.Context, repoID string) (*ResolvedFile, error)
	ResolveWith(ctx context.Context, repoID string, pin SourcePin) (*ResolvedFile, error)
}

type service struct {
	repos     output.VCSRepositoryRepository
	blobs     output.NaokifileBlobReader
	virtuals  output.NaokifileRepository
	heads     output.NaokifileHeadRepository
	revisions output.NaokifileRevisionRepository
}

var _ Service = (*service)(nil)

func NewService(
	repos output.VCSRepositoryRepository,
	blobs output.NaokifileBlobReader,
	virtuals output.NaokifileRepository,
) Service {
	return &service{repos: repos, blobs: blobs, virtuals: virtuals}
}

// NewServiceWithRevisions enables the project-scoped immutable revision model
// for callers that supply organization and project IDs in SourcePin.
//
// TODO(S2): register the revision/head repositories in presentation bootstrap
// and migrate scoped callers to this constructor before retiring virtual drafts.
func NewServiceWithRevisions(
	repos output.VCSRepositoryRepository,
	blobs output.NaokifileBlobReader,
	virtuals output.NaokifileRepository,
	heads output.NaokifileHeadRepository,
	revisions output.NaokifileRevisionRepository,
) Service {
	return &service{repos: repos, blobs: blobs, virtuals: virtuals, heads: heads, revisions: revisions}
}

func (s *service) Resolve(ctx context.Context, repoID string) (*ResolvedFile, error) {
	return s.ResolveWith(ctx, repoID, SourcePin{})
}

func (s *service) ResolveWith(ctx context.Context, repoID string, pin SourcePin) (*ResolvedFile, error) {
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

	if pin.PreferDraft && s.heads != nil && s.revisions != nil && pin.OrganizationID != "" && pin.ProjectID != "" {
		head, err := s.heads.Get(ctx, pin.OrganizationID, pin.ProjectID, repoID)
		if err != nil {
			return nil, fmt.Errorf("get revision head: %w", err)
		}
		if head != nil && head.HeadRevisionID != "" {
			revision, err := s.revisions.Get(ctx, pin.OrganizationID, pin.ProjectID, repoID, head.HeadRevisionID)
			if err != nil {
				return nil, fmt.Errorf("get head revision: %w", err)
			}
			if revision != nil {
				return &ResolvedFile{
					Content:     append([]byte(nil), revision.NormalizedContent...),
					Origin:      naokifile.OriginDatabase,
					ContentHash: revision.DocumentHash,
				}, nil
			}
		}
	}

	var blob *output.NaokifileBlob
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

	v, vErr := s.virtuals.GetByRepoID(ctx, repoID)
	draftFound := vErr == nil
	if vErr != nil && !errors.Is(vErr, output.ErrNaokifileNotFound) {
		return nil, fmt.Errorf("check virtual: %w", vErr)
	}

	if pin.PreferDraft && draftFound {
		resp := &ResolvedFile{
			Content:     v.Content,
			Origin:      naokifile.OriginDatabase,
			ContentHash: contentHash(v.Content),
		}
		if blobFound {
			ob := naokifile.OriginRepoBlob
			resp.SupersededOrigin = &ob
		}
		return resp, nil
	}

	if blobFound {
		resp := &ResolvedFile{
			Content:     blob.Content,
			Origin:      naokifile.OriginRepoBlob,
			Branch:      blob.Branch,
			CommitSHA:   blob.CommitSHA,
			ContentHash: blob.ContentHash,
		}
		if resp.ContentHash == "" {
			resp.ContentHash = contentHash(blob.Content)
		}
		if draftFound {
			db := naokifile.OriginDatabase
			resp.SupersededOrigin = &db
		}
		return resp, nil
	}

	if !draftFound {
		return nil, ErrNotFound
	}
	return &ResolvedFile{
		Content:     v.Content,
		Origin:      naokifile.OriginDatabase,
		ContentHash: contentHash(v.Content),
	}, nil
}

func contentHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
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
