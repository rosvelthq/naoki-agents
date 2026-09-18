package library

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	fsapplypatch "naokiagents/service/core/application/library/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/service/core/application/library/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/service/core/application/library/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/service/core/application/library/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/service/core/application/library/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/service/core/application/library/tools/namespaces/git/gitdiff"
	gitlog "naokiagents/service/core/application/library/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/library/tools/namespaces/git/gitstatus"
	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
	virtualdone "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	virtualreportproblem "naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

// ResolveLoopTools is the slim tool surface for W3809 Phase C merge-conflict
// resolve. Intentionally omits git_ensure (would abort/re-merge).
func ResolveLoopTools(workspaceHost *agentlooptools.Host, doneGate virtualdone.Gate) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		fsreadfile.New(workspaceHost),
		fseditfile.New(workspaceHost),
		fswritefile.New(workspaceHost),
		fsapplypatch.New(workspaceHost),
		fslistdir.New(workspaceHost),
		fsfindfiles.New(workspaceHost),
		fsgrep.New(workspaceHost),
		shellrun.New(workspaceHost),
		gitstatus.New(workspaceHost),
		gitdiff.New(workspaceHost),
		gitlog.New(workspaceHost),
		gitcommit.New(workspaceHost),
		virtualdone.New().WithGate(doneGate),
		virtualgiveup.New(),
		virtualreportproblem.New(),
	}
}
