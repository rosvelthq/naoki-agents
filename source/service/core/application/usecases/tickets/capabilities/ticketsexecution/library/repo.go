package library

import "naokiagents/service/core/application/library/execbranch"

// SplitFullName parses "owner/repo" into owner and repo segments.
func SplitFullName(full string) (owner, name string, err error) {
	return execbranch.SplitFullName(full)
}
