package vcs

import "errors"

// ErrRepoNameConflict is returned by [VCSProvider.CreateRepository] when the
// requested repository name already exists under the target account.
var ErrRepoNameConflict = errors.New("repository name already exists under this account")

// CreateRepoInput is the provider-agnostic input for repository creation.
// The owner is determined by the installation, not the caller.
type CreateRepoInput struct {
	Name        string
	Description string
	Private     bool
	AutoInit    bool
}

// CreatedRepo is the provider-agnostic result of creating a repository.
type CreatedRepo struct {
	RepoID        int64
	FullName      string
	DefaultBranch string
	Private       bool
	HTMLURL       string
}
