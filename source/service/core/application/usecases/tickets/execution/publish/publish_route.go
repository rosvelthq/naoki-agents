package publish

// WorkspacePublishRoute is VCS routing to open or update a PR for one workspace outcome.
type WorkspacePublishRoute struct {
	RepositoryID   string
	RepoKey        string
	BaseBranch     string
	InstallationID string
}
