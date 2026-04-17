package vcs

import "time"

// Identity represents an actor (author, committer, reviewer) on a VCS platform.
type Identity struct {
	Name  string
	Email string
}

// Commit represents a single commit on a VCS platform.
type Commit struct {
	SHA       string
	Message   string
	Author    Identity
	Timestamp time.Time
}
