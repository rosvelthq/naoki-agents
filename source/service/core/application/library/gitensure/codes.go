// Package gitensure detects when an exec branch is behind its base and updates
// it via merge (no force-push). Used by publish gates and the GIT_SYNC_BASE job.
package gitensure

// Code is a stable machine-readable outcome for detect/update flows (W3809 D3).
type Code string

const (
	CodeOK             Code = "ok"
	CodeBranchBehind   Code = "branch_behind"
	CodeMergeConflict  Code = "merge_conflict"
	CodeFetchFailed    Code = "fetch_failed"
	CodeBranchUpdated  Code = "branch_updated"
	CodePushFailed     Code = "push_failed"
	CodeNotARepo       Code = "not_a_repo"
)

// CTAEnqueueJob is legacy product copy for the optional POST …/git-sync
// endpoint. Publish and exec behind auto-enqueue GIT_SYNC_BASE without surfacing this CTA.
const CTAEnqueueJob = "Branch is behind its base. Enqueue GIT_SYNC_BASE (POST /v1/tickets/{ticketId}/git-sync) to boot, merge, and close the workspace."
