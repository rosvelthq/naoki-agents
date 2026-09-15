package library

import (
	"naokiagents/service/core/application/interfaces"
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
	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	gitlog "naokiagents/service/core/application/library/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/library/tools/namespaces/git/gitstatus"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	shellprocesslist "naokiagents/service/core/application/library/tools/namespaces/shell/processlist"
	shellprocesslogs "naokiagents/service/core/application/library/tools/namespaces/shell/processlogs"
	shellprocessstart "naokiagents/service/core/application/library/tools/namespaces/shell/processstart"
	shellprocessstop "naokiagents/service/core/application/library/tools/namespaces/shell/processstop"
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
		fseditfile.New(workspaceHost),
		fswritefile.New(workspaceHost),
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
