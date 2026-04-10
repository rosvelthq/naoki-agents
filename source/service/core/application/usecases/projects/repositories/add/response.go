package add

type RepoItem struct {
	LocalPath string
	Remote    string
}

type Response struct {
	Repositories []RepoItem
}
