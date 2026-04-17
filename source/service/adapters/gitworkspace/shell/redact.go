package shell

import "regexp"

// tokenPattern matches the `x-access-token:<token>@` segment that the
// InstallationCloneURL helper embeds into clone URLs. The token itself is
// opaque (GitHub uses `ghs_...` today but the prefix is not load-bearing),
// so match anything that is not `@` or whitespace.
var tokenPattern = regexp.MustCompile(`x-access-token:[^@\s]+@`)

// redactToken replaces any `x-access-token:XXX@` credentials in s with a
// placeholder. Apply before logging or wrapping shell output in an error —
// `git` echoes the remote URL into its diagnostics, which would otherwise
// leak the installation token.
func redactToken(s string) string {
	return tokenPattern.ReplaceAllString(s, "x-access-token:REDACTED@")
}
