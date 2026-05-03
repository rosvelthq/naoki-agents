package github

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"

	gh "github.com/google/go-github/v68/github"
)

// MaxFileBytes caps the per-file response size from GetFileContent. The
// agentic snapshot is small by design; bounding the cap protects callers
// from runaway repos and oversized blobs.
const MaxFileBytes = 25 * 1024 * 1024 // 25 MiB

// ListTree returns the entries at path on ref. When ref=="" the repo's
// default branch is used (resolved via the Contents API itself, which
// accepts an empty ref). When recursive==true the implementation walks
// the Git Trees API rather than Contents — Trees returns the full
// subtree in a single call and is what the agentic flow needs to reason
// about the repo shape.
func (p *Provider) ListTree(ctx context.Context, owner, repo, ref, path string, recursive bool) ([]vcs.TreeEntry, error) {
	if recursive {
		return p.listTreeRecursive(ctx, owner, repo, ref, path)
	}
	return p.listTreeFlat(ctx, owner, repo, ref, path)
}

func (p *Provider) listTreeFlat(ctx context.Context, owner, repo, ref, path string) ([]vcs.TreeEntry, error) {
	opts := &gh.RepositoryContentGetOptions{Ref: ref}
	_, dir, _, err := p.client.Repositories.GetContents(ctx, owner, repo, path, opts)
	if err != nil {
		if isNotFoundErr(err) {
			return nil, output.ErrFileNotFound
		}
		return nil, fmt.Errorf("list tree %s/%s:%s/%s: %w", owner, repo, ref, path, err)
	}
	out := make([]vcs.TreeEntry, 0, len(dir))
	for _, e := range dir {
		out = append(out, vcs.TreeEntry{
			Path: e.GetPath(),
			Type: contentTypeToTreeType(e.GetType()),
			Size: int64(e.GetSize()),
			SHA:  e.GetSHA(),
		})
	}
	return out, nil
}

func (p *Provider) listTreeRecursive(ctx context.Context, owner, repo, ref, path string) ([]vcs.TreeEntry, error) {
	branch := ref
	if branch == "" {
		def, err := p.GetDefaultBranch(ctx, owner, repo)
		if err != nil {
			return nil, fmt.Errorf("resolve default branch: %w", err)
		}
		branch = def
	}
	tree, _, err := p.client.Git.GetTree(ctx, owner, repo, branch, true)
	if err != nil {
		if isNotFoundErr(err) {
			return nil, output.ErrFileNotFound
		}
		return nil, fmt.Errorf("get tree %s/%s@%s: %w", owner, repo, branch, err)
	}

	prefix := strings.TrimPrefix(path, "/")
	entries := tree.Entries
	out := make([]vcs.TreeEntry, 0, len(entries))
	for _, e := range entries {
		ep := e.GetPath()
		if prefix != "" && !strings.HasPrefix(ep, prefix) {
			continue
		}
		out = append(out, vcs.TreeEntry{
			Path: ep,
			Type: gitTreeTypeToTreeType(e.GetType()),
			Size: int64(e.GetSize()),
			SHA:  e.GetSHA(),
		})
	}
	return out, nil
}

// GetFileContent fetches the raw bytes of a file at ref. For inline
// blobs (≤1 MiB) the Contents API returns base64; larger files require
// a follow-up Blobs API call (rare in practice for the agentic snapshot,
// which targets small config files only).
func (p *Provider) GetFileContent(ctx context.Context, owner, repo, ref, path string) ([]byte, error) {
	opts := &gh.RepositoryContentGetOptions{Ref: ref}
	file, _, _, err := p.client.Repositories.GetContents(ctx, owner, repo, path, opts)
	if err != nil {
		if isNotFoundErr(err) {
			return nil, output.ErrFileNotFound
		}
		return nil, fmt.Errorf("get file %s/%s:%s/%s: %w", owner, repo, ref, path, err)
	}
	if file == nil {
		return nil, output.ErrFileNotFound
	}
	if file.GetSize() > MaxFileBytes {
		return nil, fmt.Errorf("get file %s/%s:%s/%s: exceeds %d byte cap", owner, repo, ref, path, MaxFileBytes)
	}
	content, err := file.GetContent()
	if err != nil {
		return nil, fmt.Errorf("decode file %s/%s:%s/%s: %w", owner, repo, ref, path, err)
	}
	if content == "" && file.GetSHA() != "" {
		// Empty inline content with a non-empty SHA means the file was
		// too large to inline. Fall back to the Blobs API.
		blob, _, berr := p.client.Git.GetBlobRaw(ctx, owner, repo, file.GetSHA())
		if berr != nil {
			return nil, fmt.Errorf("get blob %s: %w", file.GetSHA(), berr)
		}
		if len(blob) > MaxFileBytes {
			return nil, fmt.Errorf("get file %s/%s:%s/%s: exceeds %d byte cap", owner, repo, ref, path, MaxFileBytes)
		}
		return blob, nil
	}
	return []byte(content), nil
}

func contentTypeToTreeType(t string) string {
	switch t {
	case "file":
		return "blob"
	case "dir":
		return "tree"
	default:
		return t
	}
}

func gitTreeTypeToTreeType(t string) string {
	switch t {
	case "blob", "tree":
		return t
	default:
		return t
	}
}

func isNotFoundErr(err error) bool {
	var gerr *gh.ErrorResponse
	if errors.As(err, &gerr) && gerr.Response != nil && gerr.Response.StatusCode == 404 {
		return true
	}
	return false
}
