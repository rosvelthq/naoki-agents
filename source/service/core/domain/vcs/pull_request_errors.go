package vcs

import "strings"

// PullRequestNotMergedError reports a provider response that completed
// successfully but did not merge the pull request.
type PullRequestNotMergedError struct {
	Message string
}

func (e *PullRequestNotMergedError) Error() string {
	if message := strings.TrimSpace(e.Message); message != "" {
		return message
	}
	return "pull request was not merged"
}
