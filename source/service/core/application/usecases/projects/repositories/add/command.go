package add

type RepoRef struct {
	LocalPath string
	Remote    string
}

type Command struct {
	OrganizationID string
	ProjectID      string
	Repos          []RepoRef
}
