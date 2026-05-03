package output

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/vcs"
)

// NaokifileBlobReader fetches the NAOKIFILE checked into a repository's
// default branch. Adapters may implement this against a clone (read from
// disk after Clone) or against the provider's content API directly — the
// usecase does not care which.
//
// The port is intentionally narrow (one method, one file) so an adapter
// can pick the cheapest path; full workspace lifecycle stays on
// [GitWorkspace].
//
// Spec: .context/plan/IP-184/07-virtual-naokifile-and-per-repo-eval.md
type NaokifileBlobReader interface {
	// Get returns the raw bytes of the NAOKIFILE at the repo's default
	// branch, or [ErrNaokifileBlobNotFound] when no NAOKIFILE exists in
	// the tree. Other errors (auth, network, transport) propagate as-is.
	Get(ctx context.Context, repo vcs.Repository) ([]byte, error)
}

// ErrNaokifileBlobNotFound signals that the repository has no NAOKIFILE
// committed at the default branch. This is a normal "draft only" state,
// not a fault: callers fall back to the database virtual NAOKIFILE.
var ErrNaokifileBlobNotFound = errors.New("naokifile blob not found")
