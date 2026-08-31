package microvm

import "strings"

// resolvePullRef qualifies a boot image for node-agent docker pull. Bare
// sha256:… digests become host/repo@sha256:… when registry settings are set.
// Already-qualified refs (containing @) and tags pass through unchanged.
func resolvePullRef(host, repository, ref string) string {
	ref = strings.TrimSpace(ref)
	host = strings.TrimSpace(host)
	repository = strings.Trim(strings.TrimSpace(repository), "/")
	if ref == "" || host == "" || repository == "" {
		return ref
	}
	if strings.Contains(ref, "@") {
		return ref
	}
	if strings.HasPrefix(ref, "sha256:") {
		return host + "/" + repository + "@" + ref
	}
	return ref
}
