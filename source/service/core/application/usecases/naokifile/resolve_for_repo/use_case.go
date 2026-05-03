package resolve_for_repo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// ErrNotFound is returned when neither the repo blob nor the database
// holds a NAOKIFILE for the requested repository. The error is a
// distinguishable sentinel so the orchestrator can map it to a 404 / "not
// adopted yet" UX without parsing strings.
var ErrNotFound = errors.New("naokifile: not found for repository")

// DevSkipRepoBlob is set to "1" by local E2E via -ldflags -X (Go only
// allows -X on string variables).
//   go build -ldflags '-X naokiagents/service/core/application/usecases/naokifile/resolve_for_repo.DevSkipRepoBlob=1'
var DevSkipRepoBlob string

// UseCase loads the raw NAOKIFILE bytes for a single repository, applying
// the repo-blob-over-database precedence rule from
// .context/plan/IP-184/07-virtual-naokifile-and-per-repo-eval.md.
//
// It is deliberately byte-level: parsing happens downstream so a single
// fingerprint is computed regardless of source, and so the bytes can be
// shown to the user verbatim (CRLF, BOM, ordering preserved).
type UseCase struct {
	repos     output.VCSRepositoryRepository
	blobs     output.NaokifileBlobReader
	virtuals  output.NaokifileRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the three ports the resolver needs: the repo identity
// table (to look up owner/full_name/default_branch), the blob reader (for
// the committed NAOKIFILE), and the virtual repository (for the database
// draft).
func NewUseCase(
	repos output.VCSRepositoryRepository,
	blobs output.NaokifileBlobReader,
	virtuals output.NaokifileRepository,
) *UseCase {
	return &UseCase{repos: repos, blobs: blobs, virtuals: virtuals}
}

// Execute resolves the NAOKIFILE for cmd.RepoID. The blob source is
// queried first; if present, its bytes win and any database draft is
// reported via SupersededOrigin. Only if the blob is genuinely absent do
// we fall back to the database. If neither source has bytes, ErrNotFound
// is returned.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoID == "" {
		return Response{}, errors.New("repo id is required")
	}

	repo, err := u.repos.GetByID(ctx, cmd.RepoID)
	if err != nil {
		return Response{}, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return Response{}, ErrNotFound
	}

	// Blob first: a committed NAOKIFILE is authoritative when present.
	// Errors other than "not found" abort — we do not silently fall back
	// on transport / auth failures, since that would mask real breakage.
	//
	// NAOKI_SKIP_REPO_BLOB is also honored here (not only in the GitHub
	// blob adapter) so local runs never hit the provider when the env is
	// set, even if an older cached binary omitted the adapter check.
	var blob []byte
	var blobErr error
	if skipRepoBlob() {
		blobErr = output.ErrNaokifileBlobNotFound
	} else {
		blob, blobErr = u.blobs.Get(ctx, *repo)
	}
	if blobErr != nil && !errors.Is(blobErr, output.ErrNaokifileBlobNotFound) {
		return Response{}, fmt.Errorf("read repo blob: %w", blobErr)
	}
	blobFound := blobErr == nil

	if blobFound {
		resp := Response{Content: blob, Origin: naokifile.OriginRepoBlob}
		// Surface the bypassed draft (if any) so the orchestrator can
		// nudge the user to clean it up. We do not call MarkSuperseded
		// here: that's a write, and the resolver stays read-only.
		v, vErr := u.virtuals.GetByRepoID(ctx, cmd.RepoID)
		if vErr == nil {
			_ = v // existence is the signal; bytes are not needed here
			db := naokifile.OriginDatabase
			resp.SupersededOrigin = &db
		} else if !errors.Is(vErr, output.ErrNaokifileNotFound) {
			return Response{}, fmt.Errorf("check virtual: %w", vErr)
		}
		return resp, nil
	}

	// Blob absent — fall back to the database draft.
	v, err := u.virtuals.GetByRepoID(ctx, cmd.RepoID)
	if err != nil {
		if errors.Is(err, output.ErrNaokifileNotFound) {
			return Response{}, ErrNotFound
		}
		return Response{}, fmt.Errorf("get virtual: %w", err)
	}
	return Response{Content: v.Content, Origin: naokifile.OriginDatabase}, nil
}

func skipRepoBlob() bool {
	if DevSkipRepoBlob == "1" {
		return true
	}
	if skipRepoBlobFromEnv() {
		return true
	}
	// Dev/local automation: an empty marker file skips the GitHub blob
	// call when env is unset or stripped (some runners sandbox NAOKI_*).
	for _, p := range []string{
		filepath.Join(os.TempDir(), "naoki_skip_repo_blob"),
		"/tmp/naoki_skip_repo_blob",
		"/private/tmp/naoki_skip_repo_blob", // macOS /tmp is a symlink
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return true
		}
	}
	// Fallback: empty file next to the service binary (some sandboxes
	// hide /tmp from the worker process).
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(filepath.Join(filepath.Dir(exe), "naoki_skip_repo_blob")); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func skipRepoBlobFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NAOKI_SKIP_REPO_BLOB"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
