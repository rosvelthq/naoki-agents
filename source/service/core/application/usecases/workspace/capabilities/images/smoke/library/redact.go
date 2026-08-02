package library

import (
	"sort"
	"strings"
)

// RedactionMask stands in for a secret value wherever it surfaced in output.
const RedactionMask = "[redacted]"

// RedactSecrets removes resolved secret values from smoke output before it is
// persisted or handed back.
//
// The smoker injects ResolvedSecrets into the container as environment
// variables, so whatever the project's SETUP or CHECK does with its own
// environment — a `set -x`, a config dump on boot, a client logging the DSN it
// connected with — lands in LogTail. LogTail is written to `repo_image_builds`
// and read back by anyone who can see the build, which turns a transient
// container log into stored cleartext.
//
// Only secrets are masked. ResolvedEnv is the plaintext half of the same
// resolve and is not sensitive by construction; masking it would cost the log
// the diagnostic value it exists for — a project with PORT=3000 would have
// every "3000" in its output replaced.
//
// This is substring masking, so it catches a value that was printed as-is, not
// one the project re-encoded (base64, a URL escape, a line-wrapped key). It
// narrows the leak; it does not license printing secrets.
func RedactSecrets(logTail string, secrets map[string]string) string {
	if logTail == "" || len(secrets) == 0 {
		return logTail
	}

	values := make([]string, 0, len(secrets))
	for _, v := range secrets {
		if v != "" {
			values = append(values, v)
		}
	}
	// Longest first: when one secret contains another, masking the short one
	// first would carve up the long one so it no longer matches.
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })

	for _, v := range values {
		logTail = strings.ReplaceAll(logTail, v, RedactionMask)
	}
	return logTail
}
