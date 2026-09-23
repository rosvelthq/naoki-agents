package library

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	agentlooptools "naokiagents/service/core/application/library/tools"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	"naokiagents/service/core/application/library/tracing"
	"naokiagents/service/core/application/unit"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// NaokifileCompletionGate refuses done while a workspace has an unverified
// NAOKIFILE change.
//
// The rule lives in completiongate; this is the part that has to touch the
// world: it asks git what changed and asks the ledger what the agent proved.
//
// It fails open on git errors. A gate that cannot read the repository has no
// evidence of a problem, and blocking on that would strand the agent in a loop
// it has no tool to escape — the failure is logged instead.
func NaokifileCompletionGate(sessions []*Session, ledger *completiongate.Ledger, log output.Logger) donetool.Gate {
	return func(ctx context.Context) (bool, string) {
		for _, s := range sessions {
			if s == nil || s.Pod == nil {
				continue
			}
			changed, err := naokifileChangedInWorkspace(ctx, s)
			if err != nil {
				if log != nil {
					// LoggerFromContext so job_id (and other worker fields) ride along;
					// workspace alone cannot tell concurrent runs of the same repo apart.
					tracing.LoggerFromContext(ctx, log).Log(domainlog.NewWarn(
						"naokifile completion gate could not read workspace diff",
						domainlog.Fields("workspace", s.Env.ShortName, "error", err.Error())))
				}
				continue
			}
			status := completiongate.Evaluate(changed, ledger.Verification(s.Env.ShortName))
			if !status.Passed {
				// A refusal is the only trace this leaves: the agent gets feedback
				// and carries on, so without a log nobody can tell afterwards
				// whether the gate ever did its job.
				if log != nil {
					tracing.LoggerFromContext(ctx, log).Log(domainlog.NewWarn(
						"naokifile completion gate blocked done",
						domainlog.Fields("workspace", s.Env.ShortName, "reason", status.Reason)))
				}
				return false, fmt.Sprintf("%s changed in workspace %q but was not verified: %s",
					completiongate.RelativePath, s.Env.ShortName, status.Reason)
			}
		}
		return true, ""
	}
}

// naokifileChangedInWorkspace reports whether the file differs from the commit
// the workspace started at, committed or not. Both halves matter: the agent may
// have committed the edit already, or may be about to call done with it still
// sitting in the working tree.
func naokifileChangedInWorkspace(ctx context.Context, s *Session) (bool, error) {
	root := agentlooptools.WorkspacePath

	tracked, err := gitPaths(ctx, s.Pod, root,
		[]string{"git", "-C", root, "diff", "--name-only", s.BaseSHA})
	if err != nil {
		return false, err
	}
	if completiongate.DiffIncludesNaokifile(tracked) {
		return true, nil
	}

	untracked, err := gitPaths(ctx, s.Pod, root,
		[]string{"git", "-C", root, "ls-files", "--others", "--exclude-standard"})
	if err != nil {
		return false, err
	}
	return completiongate.DiffIncludesNaokifile(untracked), nil
}

func gitPaths(ctx context.Context, env unit.Executor, workdir string, command []string) ([]string, error) {
	res, err := env.Exec(ctx, command, workdir)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("%s: exit %d: %s", strings.Join(command, " "), res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	lines := strings.Split(res.Stdout, "\n")
	paths := make([]string, 0, len(lines))
	for _, line := range lines {
		if p := strings.TrimSpace(line); p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}
