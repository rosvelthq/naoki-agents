// Package publish posts the consolidated plan comment for a
// completed EVALUATION job and is idempotent on re-runs.
//
// The use case finds (or creates) a SYSTEM thread on the origin ticket,
// checks whether a prior post carrying the marker `<!-- naoki-evaluation:
// <jobID> -->` exists in that thread, and only inserts a new message when
// no such post is found. The marker is always embedded in the message body
// so the workbench and any future GitHub-mirroring flow can de-duplicate.
//
// v1 only implements the internal-ticket path. GitHub-issue-backed tickets
// are recognised but deferred — the use case returns [ErrGitHubNotImplemented].
package publish
