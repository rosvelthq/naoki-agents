package listrepositorylinks

import (
	"naokiagents/service/core/application/interfaces"
	"time"
)

type Link struct {
	ID              string
	ProjectID       string
	InstallationID  string
	Provider        string
	RepoID          int64
	RepoFullName    string
	CreatedByUserID string
	CreatedAt       time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Links []Link
}
