package vcs

import "time"

// PRState represents the lifecycle state of a pull request.
type PRState string

const (
	PRStateOpen   PRState = "OPEN"
	PRStateDraft  PRState = "DRAFT"
	PRStateClosed PRState = "CLOSED"
	PRStateMerged PRState = "MERGED"
)

// PRMergeableStateDirty is GitHub's mergeable_state value for a pull request
// that has conflicts with its base branch.
const PRMergeableStateDirty = "dirty"

// MergeMethod determines how a pull request is integrated into the base branch.
type MergeMethod string

const (
	MergeMethodMerge  MergeMethod = "MERGE"
	MergeMethodSquash MergeMethod = "SQUASH"
	MergeMethodRebase MergeMethod = "REBASE"
)

// PullRequest represents a pull/merge request on a VCS platform.
type PullRequest struct {
	Number int
	Title  string
	Body   string
	State  PRState
	// MergeableState is the provider mergeability value (for example GitHub's
	// clean, dirty, behind, blocked, unstable, unknown, draft, or has_hooks).
	// It is empty when the provider did not report one.
	MergeableState string
	HeadBranch     string
	BaseBranch     string
	HTMLURL        string
	Author         Identity
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CreatePRInput contains the fields required to open a new pull request.
type CreatePRInput struct {
	Title      string
	Body       string
	HeadBranch string
	BaseBranch string
}

// UpdatePRInput contains optional fields for updating an existing pull request.
// State transitions use dedicated methods (ClosePR, MergePR).
type UpdatePRInput struct {
	Title *string
	Body  *string
}

// FileStatus describes how a file was changed in a pull request.
type FileStatus string

const (
	FileStatusAdded    FileStatus = "ADDED"
	FileStatusRemoved  FileStatus = "REMOVED"
	FileStatusModified FileStatus = "MODIFIED"
	FileStatusRenamed  FileStatus = "RENAMED"
)

// PRFile represents a single file changed in a pull request.
type PRFile struct {
	Filename string
	Status   FileStatus
	Patch    string
}
