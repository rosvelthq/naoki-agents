package vcs

import "time"

// IssueState represents the lifecycle state of an issue. Uppercase tokens
// match the convention used by PRState / ReviewState elsewhere in this
// package — the GitHub adapter normalizes from GitHub's lowercase strings.
type IssueState string

const (
	IssueStateOpen   IssueState = "OPEN"
	IssueStateClosed IssueState = "CLOSED"
)

// Issue represents a single issue on a VCS platform. Labels are read-only at
// this stage; IP-190 may add write methods if the sync direction requires it.
type Issue struct {
	Number    int
	Title     string
	Body      string
	State     IssueState
	Author    Identity
	Labels    []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IssueComment is a single comment posted on an issue (or PR — GitHub treats
// PR conversation comments as issue comments).
type IssueComment struct {
	ID        int64
	Body      string
	Author    Identity
	CreatedAt time.Time
	UpdatedAt time.Time
}
