package list

import (
	"naokiagents/service/core/application/interfaces"
	"time"
)

type Link struct {
	ID             string
	ProjectID      string
	InstallationID string
	Provider       string
	// RepositoryID is the Naoki UUID of vcs_repositories (variables API key).
	RepositoryID         string
	RepoID               int64
	RepoFullName         string
	DefaultBranch        string
	CreatedByUserID      string
	CreatedAt            time.Time
	NaokifileStatus      string
	NaokifileError       string
	NaokifileEvaluatedAt *time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Links []Link
}
