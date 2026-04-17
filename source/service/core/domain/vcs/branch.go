package vcs

// Branch represents a named ref on a VCS platform.
type Branch struct {
	Name    string
	HeadSHA string
}
