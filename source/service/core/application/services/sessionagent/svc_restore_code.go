package sessionagent

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

// restoreTimeout bounds a code restore: a handful of execs plus a fetch and a
// push. It is detached from the request so a client that goes away cannot
// cut git in half.
const restoreTimeout = 3 * time.Minute

// Notes the app shows when the code did not (fully) follow the rewind.
const (
	noteNoWorkspace = "The workspace is not running, so only the conversation was rewound."
	notePushPending = "The code was restored in the workspace, but pushing the branch failed; the next turn retries it."
)

// RestoreDeps wires the code restore of "undo to here": the session's
// environments, the ecosystem that executes in them, and what mints a fresh
// clone URL for the fetch and the push.
type RestoreDeps struct {
	Envs         output.EnvironmentRepository
	Provider     agentlooptools.Provisioner
	Repositories output.VCSRepositoryRepository
	VCS          output.VCSProviderRegistry
}

// NewCodeRestorer builds the restore side of the session service on its own:
// it needs none of the agent loop.
func NewCodeRestorer(d RestoreDeps) interfaces.SessionCodeRestoreService {
	return &service{envs: d.Envs, ecosystems: d.Provider, repos: d.Repositories, vcs: d.VCS}
}

var _ interfaces.SessionCodeRestoreService = (*service)(nil)

// RestoreCode restores the primary workspace — the one whose head each
// turn_ended records (see turnHead) — to req.SHA. Only a running environment
// counts: a stopped one is not booted for this.
func (s *service) RestoreCode(ctx context.Context, req interfaces.SessionCodeRestoreRequest) (interfaces.SessionCodeRestoreResult, error) {
	if s.envs == nil || s.ecosystems == nil || strings.TrimSpace(req.TicketID) == "" {
		return interfaces.SessionCodeRestoreResult{Note: noteNoWorkspace}, nil
	}
	host := agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(req.TicketID, s.envs))
	var name string
	var env unit.Executor
	for _, n := range host.WorkspaceNames() {
		if e, ok := host.ResolveWorkspace(n); ok {
			name, env = n, e
			break
		}
	}
	if env == nil {
		return interfaces.SessionCodeRestoreResult{Note: noteNoWorkspace}, nil
	}
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	res, err := gitpersist.Restore(runCtx, env, req.SHA, gitpersist.RestoreOptions{
		Message:          req.Message,
		RefreshRemoteURL: s.refreshRemoteURLForEnv(req.TicketID, env),
	})
	out := interfaces.SessionCodeRestoreResult{HeadSHA: res.HeadSHA, Branch: res.Branch}
	if err == nil {
		out.Restored = true
		return out, nil
	}
	slog.Warn("session code restore failed", "workspace", name, "sha", req.SHA, "err", redactURLCredentials(err.Error()))
	var re *gitpersist.RestoreError
	if !errors.As(err, &re) {
		out.Note = "Could not restore the code, so only the conversation was rewound."
		return out, nil
	}
	if re.Step == gitpersist.RestorePush && res.Committed {
		out.Restored = true
		out.Note = notePushPending
		return out, nil
	}
	out.Note = "Could not " + string(re.Step) + ", so only the conversation was rewound."
	return out, nil
}

var urlCredentials = regexp.MustCompile(`(https?://)[^/@\s]+@`)

// redactURLCredentials drops the user:token part of URLs git may echo back.
func redactURLCredentials(s string) string {
	return urlCredentials.ReplaceAllString(s, "${1}***@")
}
