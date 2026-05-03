package vcs

// TreeEntry is a single node in a repository tree listing — the result
// of a recursive or path-scoped tree fetch from a VCS provider.
//
// Type is "blob" for files, "tree" for subdirectories. Size is the file
// size in bytes (zero for trees and when the provider omits it). SHA is
// the provider-native object identifier; opaque to the domain.
type TreeEntry struct {
	Path string
	Type string
	Size int64
	SHA  string
}
