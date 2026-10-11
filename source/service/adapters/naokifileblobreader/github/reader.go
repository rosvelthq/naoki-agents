// Package github implements [output.NaokifileBlobReader] by delegating
// to a [output.VCSProvider] — no clone, no workspace lifecycle, just one
// content-API call per Get.
//
// The wiring takes a registry rather than a provider so the reader can
// serve repositories across multiple installations from a single binding.
package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// naokifilePath is the committed NAOKIFILE location in the repository tree.
const naokifilePath = ".naoki/NAOKIFILE"

type Reader struct {
	registry output.VCSProviderRegistry
}

var _ output.NaokifileBlobReader = (*Reader)(nil)

// NewReader resolves a fresh provider per call from the registry.
func NewReader(registry output.VCSProviderRegistry) *Reader {
	return &Reader{registry: registry}
}

func (r *Reader) Get(ctx context.Context, repo vcs.Repository) (*output.NaokifileBlob, error) {
	// Local/dev: skip the GitHub content API and fall through to the
	// virtual_naokifiles draft in resolve_for_repo (no App token needed).
	switch strings.TrimSpace(strings.ToLower(os.Getenv("INTERNAL__DEV__SKIP_REPO_BLOB"))) {
	case "1", "true", "yes", "on":
		return nil, output.ErrNaokifileBlobNotFound
	}
	if repo.InstallationRID == "" || repo.FullName == "" {
		return nil, errors.New("repository missing installation_rid or full_name")
	}
	owner, name, err := splitFullName(repo.FullName)
	if err != nil {
		return nil, err
	}
	provider, err := r.registry.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return nil, fmt.Errorf("acquire provider: %w", err)
	}
	branch := strings.TrimSpace(repo.DefaultBranch)
	if branch == "" {
		branch, err = provider.GetDefaultBranch(ctx, owner, name)
		if err != nil {
			return nil, fmt.Errorf("resolve default branch: %w", err)
		}
	}
	body, err := provider.GetFileContent(ctx, owner, name, branch, naokifilePath)
	if errors.Is(err, output.ErrFileNotFound) {
		return nil, output.ErrNaokifileBlobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read NAOKIFILE: %w", err)
	}
	sum := sha256.Sum256(body)
	out := &output.NaokifileBlob{
		Content:     body,
		Branch:      branch,
		ContentHash: hex.EncodeToString(sum[:]),
	}
	if tip, cerr := provider.GetLatestCommit(ctx, owner, name, branch); cerr == nil && tip != nil {
		out.CommitSHA = tip.SHA
	}
	return out, nil
}

func splitFullName(full string) (owner, repo string, err error) {
	i := strings.IndexByte(full, '/')
	if i <= 0 || i == len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full_name %q", full)
	}
	return full[:i], full[i+1:], nil
}
