package docker

import "strings"

// ResolvePullRef qualifies ref for docker pull. Bare sha256:… digests become
// host/repo@sha256:… when registry settings are configured. Already-qualified
// refs (containing @) and non-digest refs pass through unchanged.
func ResolvePullRef(host, repository, ref string) string {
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
