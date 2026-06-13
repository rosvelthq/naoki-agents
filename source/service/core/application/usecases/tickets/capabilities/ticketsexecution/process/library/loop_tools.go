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
	virtualaskclarification "naokiagents/service/core/application/library/tools/namespaces/virtual/askclarification"
	virtualdone "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	virtualreportblocked "naokiagents/service/core/application/library/tools/namespaces/virtual/reportblocked"
	virtualreportproblem "naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	webhttprequest "naokiagents/service/core/application/library/tools/namespaces/web/httprequest"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// ExecutionLoopTools is the tool surface for the ticket execution agent loop.
func ExecutionLoopTools(host *agentlooptools.Host, webSearch output.WebSearchProvider, webFetch output.WebFetchProvider) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		fsreadfile.New(host),
		fseditfile.New(host),
		fswritefile.New(host),
		fsapplypatch.New(host),
		fslistdir.New(host),
		fsfindfiles.New(host),
		fsgrep.New(host),
		shellrun.New(host),
		gitstatus.New(host),
		gitdiff.New(host),
		gitlog.New(host),
		gitcommit.New(host),
		webhttprequest.New(host),
		websearch.New(webSearch),
		webfetch.New(webFetch),
		virtualdone.New(),
		virtualgiveup.New(),
		virtualaskclarification.New(),
		virtualreportblocked.New(),
		virtualreportproblem.New(),
	}
}
