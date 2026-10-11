package library

import (
	"naokiagents/service/core/application/library/gitpersist"
	agentlooptools "naokiagents/service/core/application/library/tools"
	virtualreportproblem "naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	fsapplypatch "naokiagents/services/agentruntime/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/services/agentruntime/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/services/agentruntime/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/services/agentruntime/tools/namespaces/fs/grep"
	fslistdir "naokiagents/services/agentruntime/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/services/agentruntime/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/services/agentruntime/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/services/agentruntime/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/services/agentruntime/tools/namespaces/git/gitdiff"
	gitlog "naokiagents/services/agentruntime/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/services/agentruntime/tools/namespaces/git/gitstatus"
	shellrun "naokiagents/services/agentruntime/tools/namespaces/shell/run"
	virtualdone "naokiagents/services/agentruntime/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/services/agentruntime/tools/namespaces/virtual/giveup"
)

// ResolveLoopTools is the slim tool surface for W3809 Phase C merge-conflict
// resolve. Intentionally omits git_ensure (would abort/re-merge).
func ResolveLoopTools(workspaceHost *agentlooptools.Host, doneGate virtualdone.Gate) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		fsreadfile.New(workspaceHost),
		fseditfile.New(workspaceHost, gitpersist.WriteGuard{}),
		fswritefile.New(workspaceHost, gitpersist.WriteGuard{}),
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
