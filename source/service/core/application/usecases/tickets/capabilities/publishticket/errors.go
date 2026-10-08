package publishticket

import "errors"

var (
	ErrPullRequestDraft    = errors.New("pull request is a draft")
	ErrPullRequestConflict = errors.New("pull request has conflicts with its base branch")
	ErrNoOpenPullRequest   = errors.New("no open pull request to publish")
)
