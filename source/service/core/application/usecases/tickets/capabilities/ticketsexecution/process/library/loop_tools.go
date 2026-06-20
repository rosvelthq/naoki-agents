package library

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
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
	virtualaskclarification "naokiagents/service/core/application/library/tools/namespaces/virtual/askclarification"
	virtualdone "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	virtualreportblocked "naokiagents/service/core/application/library/tools/namespaces/virtual/reportblocked"
	virtualreportproblem "naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	virtualupdateplan "naokiagents/service/core/application/library/tools/namespaces/virtual/updateplan"
	webhttprequest "naokiagents/service/core/application/library/tools/namespaces/web/httprequest"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// ExecutionLoopTools is the tool surface for the ticket execution agent loop.
func ExecutionLoopTools(workspaceHost *agentlooptools.Host, naokiHost naokihost.Host, webSearch output.WebSearchProvider, webFetch output.WebFetchProvider) []agentloopsvc.Tool {
	tools := []agentloopsvc.Tool{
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
		webhttprequest.New(workspaceHost),
		websearch.New(webSearch),
		webfetch.New(webFetch),
		virtualupdateplan.New(),
		virtualdone.New(),
		virtualgiveup.New(),
		virtualaskclarification.New(),
		virtualreportblocked.New(),
		virtualreportproblem.New(),
	}
	if naokiHost != nil {
		tools = append(tools, naoki.NaokiTools(naokiHost)...)
	}
	return tools
}
