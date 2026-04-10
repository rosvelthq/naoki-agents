package add

type RepoRef struct {
	LocalPath string
	Remote    string
}

type Command struct {
	AccountID   string
	ProjectName string
	Repos       []RepoRef
}
