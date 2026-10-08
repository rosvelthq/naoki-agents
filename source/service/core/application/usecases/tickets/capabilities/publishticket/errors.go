package publishticket

import "errors"

var (
	ErrPullRequestDraft  = errors.New("pull request is a draft")
	ErrNoOpenPullRequest = errors.New("no open pull request to publish")
)
