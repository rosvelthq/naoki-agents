package interfaces

import (
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// ExecWorkspace is one linked repo ready for bootstrap.
type ExecWorkspace struct {
	Repo            vcs.Repository
	Owner           string
	Name            string
	ShortName       string
	Branch          string
	Provider        output.VCSProvider
	InstallationRID string
	Build           *repoimagebuild.Build
	Naoki           naokifile.Naokifile
	Env             *ResolvedRuntime
}
