package library

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitpersist"
	agentlooptools "naokiagents/service/core/application/library/tools"
	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	virtualaskclarification "naokiagents/service/core/application/library/tools/namespaces/virtual/askclarification"
	virtualreportblocked "naokiagents/service/core/application/library/tools/namespaces/virtual/reportblocked"
	virtualreportproblem "naokiagents/service/core/application/library/tools/namespaces/virtual/reportproblem"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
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
	shellprocesslist "naokiagents/services/agentruntime/tools/namespaces/shell/processlist"
	shellprocesslogs "naokiagents/services/agentruntime/tools/namespaces/shell/processlogs"
	shellprocessstart "naokiagents/services/agentruntime/tools/namespaces/shell/processstart"
	shellprocessstop "naokiagents/services/agentruntime/tools/namespaces/shell/processstop"
	shellrun "naokiagents/services/agentruntime/tools/namespaces/shell/run"
	virtualdone "naokiagents/services/agentruntime/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/services/agentruntime/tools/namespaces/virtual/giveup"
	virtualupdateplan "naokiagents/services/agentruntime/tools/namespaces/virtual/updateplan"
	webhttprequest "naokiagents/services/agentruntime/tools/namespaces/web/httprequest"
)

// MCPDeps carries the optional MCP wiring for a loop: a provider, the
// servers service, and the (org, project) the loop runs for. When
// Provider or Servers is nil (kill-switch / not configured) no MCP
// meta-tools are injected.
type MCPDeps struct {
	Provider  output.MCPProvider
	Servers   interfaces.MCPServersService
	OrgID     string
	ProjectID string
}

// ExecutionLoopTools is the tool surface for the ticket execution agent loop.
// doneGate may be nil, in which case done exits unconditionally.
func ExecutionLoopTools(workspaceHost *agentlooptools.Host, naokiHost naokihost.Host, webSearch output.WebSearchProvider, webFetch output.WebFetchProvider, mcpDeps MCPDeps, naokifileDeps nfworkspace.Deps, doneGate virtualdone.Gate) []agentloopsvc.Tool {
	tools := []agentloopsvc.Tool{
		fsreadfile.New(workspaceHost),
		fseditfile.New(workspaceHost, gitpersist.WriteGuard{}),
		fswritefile.New(workspaceHost, gitpersist.WriteGuard{}),
		fsapplypatch.New(workspaceHost),
		fslistdir.New(workspaceHost),
		fsfindfiles.New(workspaceHost),
		fsgrep.New(workspaceHost),
		shellrun.New(workspaceHost),
		shellprocessstart.New(workspaceHost),
		shellprocesslist.New(workspaceHost),
		shellprocesslogs.New(workspaceHost),
		shellprocessstop.New(workspaceHost),
		gitstatus.New(workspaceHost),
		gitdiff.New(workspaceHost),
		gitlog.New(workspaceHost),
		gitcommit.New(workspaceHost),
		gitensuretool.New(workspaceHost),
		webhttprequest.New(workspaceHost),
		websearch.New(webSearch),
		webfetch.New(webFetch),
		virtualupdateplan.New(),
		virtualdone.New().WithGate(doneGate),
		virtualgiveup.New(),
		virtualaskclarification.New(),
		virtualreportblocked.New(),
		virtualreportproblem.New(),
	}
	if naokiHost != nil {
		tools = append(tools, naoki.NaokiTools(naokiHost)...)
	}
	if mcpDeps.Provider != nil && mcpDeps.Servers != nil {
		tools = append(tools, mcp.Tools(mcpDeps.Provider, mcpDeps.Servers, mcpDeps.OrgID, mcpDeps.ProjectID)...)
	}
	if workspaceHost != nil {
		tools = append(tools, nfworkspace.Tools(workspaceHost, naokifileDeps)...)
	}
	return tools
}
