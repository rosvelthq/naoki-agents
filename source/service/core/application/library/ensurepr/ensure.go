// Package ensurepr opens or reuses a pull request for a head branch via VCSProvider.
// Platform-owned: same responsibility as TICKETS_EXECUTION publish, usable from boot/session.
package ensurepr

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Input identifies the PR to ensure.
type Input struct {
	Owner      string
	Repo       string
	HeadBranch string
	BaseBranch string
	Title      string
	Body       string
}

// Result reports the open PR.
type Result struct {
	Number  int
	URL     string
	Created bool
}

// Ensure finds an open PR for HeadBranch or creates one. Idempotent.
func Ensure(ctx context.Context, provider output.VCSProvider, in Input) (Result, error) {
	if provider == nil {
		return Result{}, fmt.Errorf("ensurepr: provider is nil")
	}
	owner := strings.TrimSpace(in.Owner)
	repo := strings.TrimSpace(in.Repo)
	head := strings.TrimSpace(in.HeadBranch)
	base := strings.TrimSpace(in.BaseBranch)
	if owner == "" || repo == "" || head == "" || base == "" {
		return Result{}, fmt.Errorf("ensurepr: owner, repo, head, and base are required")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = fmt.Sprintf("[naoki] %s", head)
	}
	body := in.Body
	if strings.TrimSpace(body) == "" {
		body = "Naoki execution branch. Work in progress."
	}

	existing, err := findOpenByHead(ctx, provider, owner, repo, head)
	if err != nil {
		return Result{}, err
	}
	if existing != nil {
		// Reuse as-is: do not UpdatePR on every ensure (session turns call this
		// repeatedly and would wipe human PR body edits / burn API quota).
		url := existing.HTMLURL
		if url == "" {
			url = fmt.Sprintf("https://github.com/%s/%s/pull/%d", owner, repo, existing.Number)
		}
		return Result{Number: existing.Number, URL: url}, nil
	}

	pr, err := provider.CreatePR(ctx, owner, repo, vcs.CreatePRInput{
		Title:      title,
		Body:       body,
		HeadBranch: head,
		BaseBranch: base,
	})
	if err != nil {
		return Result{}, fmt.Errorf("ensurepr: create PR: %w", err)
	}
	url := pr.HTMLURL
	if url == "" {
		url = fmt.Sprintf("https://github.com/%s/%s/pull/%d", owner, repo, pr.Number)
	}
	return Result{Number: pr.Number, URL: url, Created: true}, nil
}

// FindOpen returns the open PR whose head branch equals `head`, or nil when
// none exists. Unlike Ensure it never creates a PR — the manual publish action
// uses it to locate a ticket's existing PR by its deterministic branch (e.g.
// interactive sessions open PRs via Ensure but record no EXECUTED event).
func FindOpen(ctx context.Context, provider output.VCSProvider, owner, repo, head string) (*vcs.PullRequest, error) {
	if provider == nil {
		return nil, fmt.Errorf("ensurepr: provider is nil")
	}
	return findOpenByHead(ctx, provider, strings.TrimSpace(owner), strings.TrimSpace(repo), strings.TrimSpace(head))
}

func findOpenByHead(ctx context.Context, provider output.VCSProvider, owner, repo, head string) (*vcs.PullRequest, error) {
	prs, err := provider.ListOpenPullRequests(ctx, owner, repo, output.ListOpenPROpts{
		HeadBranchPrefix: head,
	})
	if err != nil {
		return nil, fmt.Errorf("ensurepr: list open PRs: %w", err)
	}
	for i := range prs {
		if prs[i].HeadBranch == head {
			return &prs[i], nil
		}
	}
	return nil, nil
}
