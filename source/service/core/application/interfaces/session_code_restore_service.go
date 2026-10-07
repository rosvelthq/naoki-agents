package interfaces

import "context"

// SessionCodeRestoreService puts a session's code back to an earlier commit
// ("undo to here", forks S2): a new commit on the session branch whose files
// are those of the commit, pushed normally. It works through the session's
// live workspace only, so the preview (same /workspace) follows by itself.
type SessionCodeRestoreService interface {
	// RestoreCode never fails the caller for a workspace or git problem: it
	// reports Restored=false with a short Note instead. An error is
	// unexpected (a bug, a broken dependency).
	RestoreCode(ctx context.Context, req SessionCodeRestoreRequest) (SessionCodeRestoreResult, error)
}

type SessionCodeRestoreRequest struct {
	TicketID string
	// SHA is the commit (40 hex) whose files the branch gets back.
	SHA string
	// Message is the restore commit's message.
	Message string
}

type SessionCodeRestoreResult struct {
	// Restored means the workspace now holds SHA's files.
	Restored bool
	// HeadSHA is the branch head afterwards (the restore commit, or the
	// unchanged head when the files already matched).
	HeadSHA string
	Branch  string
	// Note says, briefly and without git output, why the code was not
	// restored, or what is left pending (a push the next turn retries).
	Note string
}
