package sessionagent

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitcloneurl"
	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

const emergencyFallbackReason = "emergency fallback"

// headReadTimeout bounds the HEAD read after persist: recording the commit is
// best effort and must never hold the turn open.
const headReadTimeout = 30 * time.Second

// persistReport is what persistFanout hands back to RunTurn: the note for the
// final message and the commit the turn ended on (empty when unknown).
type persistReport struct {
	Note    string
	HeadSHA string
	Branch  string
}

// persistFanout runs one persist sub-agent loop per active workspace after the
// principal turn. No persist_* SSE — outcomes become optional final-message notes.
func (s *service) persistFanout(ctx context.Context, req interfaces.SessionAgentTurnRequest) persistReport {
	if s.envs == nil || s.ecosystems == nil || req.Ticket == nil {
		return persistReport{}
	}
	// Resolve through the host rather than asking a fake ecosystem for its pods.
	// The resolver re-reads on every call, so a workspace enabled earlier in this
	// turn is visible here.
	host := agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(req.Ticket.ID, s.envs))
	envs := make(map[string]unit.Executor)
	var names []string
	for _, name := range host.WorkspaceNames() {
		if env, ok := host.ResolveWorkspace(name); ok {
			envs[name] = env
			names = append(names, name)
		}
	}
	if len(envs) == 0 {
		return persistReport{}
	}
	var outcomes []workspacePersistOutcome
	var note string
	if s.persistAgent == nil {
		ticketID := ""
		if req.Ticket != nil {
			ticketID = req.Ticket.ID
		}
		outcomes = s.emergencyPersistAll(ctx, envs, ticketID)
		note = persistOutcomeNote(outcomes)
	} else {
		model := strings.TrimSpace(req.Model)
		var notes []string
		for name, env := range envs {
			o := s.persistOne(ctx, name, env, model, req)
			outcomes = append(outcomes, o)
			notes = append(notes, persistOneNote(o))
		}
		note = strings.Join(filterEmpty(notes), "\n")
	}
	report := persistReport{Note: note}
	report.HeadSHA, report.Branch = turnHead(ctx, names[0], envs[names[0]], outcomes)
	return report
}

// turnHead is the commit the turn ended on, for its turn_ended row. Only the
// primary workspace counts — the first by name (the host's names are sorted) —
// because a turn_ended row holds one point; multi-repo sessions record that
// repo alone. A commit the persist just made is used as-is; otherwise (nothing
// to persist, rejected, failed) HEAD is read from the workspace, which still
// names the last persisted commit. Any failure yields empty values: recording
// the point is best effort and never fails the turn.
func turnHead(ctx context.Context, name string, env unit.Executor, outcomes []workspacePersistOutcome) (sha, branch string) {
	for _, o := range outcomes {
		if o.Name == name && o.Action == "committed" && gitpersist.IsCommitSHA(o.CommitSHA) && o.Branch != "" {
			return o.CommitSHA, o.Branch
		}
	}
	if env == nil {
		return "", ""
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), headReadTimeout)
	defer cancel()
	sha, branch, err := gitpersist.Head(readCtx, env)
	if err != nil {
		slog.Warn("session turn head unavailable", "workspace", name, "err", err)
		return "", ""
	}
	return sha, branch
}

func (s *service) persistOne(ctx context.Context, name string, env unit.Executor, model string, req interfaces.SessionAgentTurnRequest) workspacePersistOutcome {
	out := workspacePersistOutcome{Name: name}
	ticketID := ""
	if req.Ticket != nil {
		ticketID = req.Ticket.ID
	}
	result, err := s.persistAgent.Run(ctx, interfaces.PersistAgentInput{
		Pod:              env,
		WorkspacePath:    agentlooptools.WorkspacePath,
		Model:            model,
		OrganizationID:   req.OrgID,
		ProjectID:        req.ProjectID,
		AccountID:        req.AccountID,
		TicketID:         ticketID,
		ThreadID:         req.ThreadID,
		RefreshRemoteURL: s.refreshRemoteURLForEnv(ticketID, env),
	})
	if err != nil {
		out.Action = "failed"
		out.Error = err.Error()
		slog.Warn("session persist agent error; emergency fallback", "workspace", name, "err", err)
		s.emergencyFallback(ctx, name, env, ticketID, &out)
		return out
	}
	switch result.Action {
	case interfaces.PersistActionCommit:
		out.Action = "committed"
		out.CommitSHA = result.CommitSHA
		out.Branch = result.Branch
		out.Message = result.CommitMessage
	case interfaces.PersistActionReject:
		out.Action = "rejected"
		out.Reason = result.RejectReason
		// Never emergency-push a rejected tree (may contain secrets).
	case interfaces.PersistActionSkip:
		out.Action = "skipped"
		out.Reason = "nothing to persist"
	case interfaces.PersistActionFailed:
		out.Action = "failed"
		out.Error = result.Failure
		slog.Warn("session persist agent failed; emergency fallback",
			"workspace", name, "failure", result.Failure)
		s.emergencyFallback(ctx, name, env, ticketID, &out)
	default:
		out.Action = "failed"
		out.Error = "unknown persist action"
		s.emergencyFallback(ctx, name, env, ticketID, &out)
	}
	return out
}

func (s *service) emergencyFallback(ctx context.Context, name string, env unit.Executor, ticketID string, out *workspacePersistOutcome) {
	res, err := gitpersist.Persist(ctx, env, gitpersist.Options{
		Message:          gitpersist.DefaultEmergencyMessage,
		Force:            true,
		RefreshRemoteURL: s.refreshRemoteURLForEnv(ticketID, env),
	})
	if err != nil {
		slog.Warn("session persist emergency fallback failed", "workspace", name, "err", err)
		out.Error = fmt.Sprintf("%s; emergency fallback failed: %v", out.Error, err)
		return
	}
	if applyEmergencyResult(out, res) {
		return
	}
}

func (s *service) emergencyPersistAll(ctx context.Context, envs map[string]unit.Executor, ticketID string) []workspacePersistOutcome {
	out := make([]workspacePersistOutcome, 0, len(envs))
	for name, env := range envs {
		o := workspacePersistOutcome{Name: name}
		res, err := gitpersist.Persist(ctx, env, gitpersist.Options{
			Message:          gitpersist.DefaultEmergencyMessage,
			Force:            true,
			RefreshRemoteURL: s.refreshRemoteURLForEnv(ticketID, env),
		})
		if err != nil {
			o.Action = "failed"
			o.Error = err.Error()
			out = append(out, o)
			continue
		}
		if applyEmergencyResult(&o, res) {
			out = append(out, o)
			continue
		}
		o.Action = "skipped"
		o.Reason = res.Skipped
		if o.Reason == "" {
			o.Reason = "nothing to persist"
		}
		out = append(out, o)
	}
	return out
}

// refreshRemoteURLForEnv mints a fresh clone URL for the workspace's current
// origin owner/repo. Multi-repo sessions share one environment row, so using
// only that row's RepositoryID would rewrite every workspace remote to the
// same repo and break push ("index-pack" / missing objects).
func (s *service) refreshRemoteURLForEnv(ticketID string, env unit.Executor) func(context.Context) (string, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" || env == nil || s.envs == nil || s.repos == nil || s.vcs == nil {
		return nil
	}
	return func(ctx context.Context) (string, error) {
		owner, repo, err := originOwnerRepo(ctx, env)
		if err != nil {
			return "", err
		}
		instRID, err := s.installationRIDForTicket(ctx, ticketID)
		if err != nil {
			return "", err
		}
		return gitcloneurl.ForOwnerRepo(ctx, s.vcs, instRID, owner, repo)
	}
}

func (s *service) installationRIDForTicket(ctx context.Context, ticketID string) (string, error) {
	row, err := s.envs.GetActiveByTicketID(ctx, ticketID)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", fmt.Errorf("no active environment for ticket %s", ticketID)
	}
	repo, err := s.repos.GetByID(ctx, row.RepositoryID)
	if err != nil {
		return "", err
	}
	if repo == nil {
		return "", fmt.Errorf("repository %s not found", row.RepositoryID)
	}
	rid := strings.TrimSpace(repo.InstallationRID)
	if rid == "" {
		return "", fmt.Errorf("repository %s has no installation rid", row.RepositoryID)
	}
	return rid, nil
}

func originOwnerRepo(ctx context.Context, env unit.Executor) (owner, repo string, err error) {
	ws := agentlooptools.WorkspacePath
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "remote", "get-url", "origin"}, ws)
	if err != nil {
		return "", "", err
	}
	if res.ExitCode != 0 {
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return "", "", fmt.Errorf("git remote get-url: exit %d: %s", res.ExitCode, errText)
	}
	return gitcloneurl.OwnerRepoFromRemoteURL(strings.TrimSpace(res.Stdout))
}

// applyEmergencyResult maps a gated emergency Persist result onto out.
// Returns true when the result fully settled the outcome (secret refuse or success).
func applyEmergencyResult(out *workspacePersistOutcome, res gitpersist.Result) bool {
	if secretsRefused(res.Skipped) {
		out.Action = "rejected"
		out.Reason = res.Skipped
		out.Error = ""
		return true
	}
	if res.Committed || res.Pushed {
		out.Action = "committed"
		out.CommitSHA = res.HeadSHA
		out.Branch = res.Branch
		out.Message = gitpersist.DefaultEmergencyMessage
		out.Error = ""
		out.Reason = emergencyFallbackReason
		return true
	}
	return false
}

func secretsRefused(skipped string) bool {
	s := strings.ToLower(skipped)
	return strings.Contains(s, "secret-like") || strings.Contains(s, "refusing secret")
}

type workspacePersistOutcome struct {
	Name      string
	Action    string
	CommitSHA string
	Branch    string
	Message   string
	Reason    string
	Error     string
}

func persistOneNote(o workspacePersistOutcome) string {
	switch o.Action {
	case "committed":
		if o.Reason == emergencyFallbackReason {
			return fmt.Sprintf("persist %s: emergency committed branch=%s head=%s", o.Name, o.Branch, o.CommitSHA)
		}
		return fmt.Sprintf("persist %s: committed branch=%s head=%s", o.Name, o.Branch, o.CommitSHA)
	case "rejected":
		return fmt.Sprintf("persist %s rejected: %s", o.Name, o.Reason)
	case "failed":
		return fmt.Sprintf("persist %s failed: %s", o.Name, o.Error)
	default:
		return ""
	}
}

func persistOutcomeNote(outcomes []workspacePersistOutcome) string {
	var notes []string
	for _, o := range outcomes {
		if n := persistOneNote(o); n != "" {
			notes = append(notes, n)
		}
	}
	return strings.Join(notes, "\n")
}

func filterEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
