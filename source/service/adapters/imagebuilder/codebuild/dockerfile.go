package codebuild

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/domain/naokifile"
)

const ensureGitScript = `set -e; if command -v git >/dev/null 2>&1; then exit 0; fi; ` +
	`if command -v apk >/dev/null 2>&1; then apk add --no-cache git; ` +
	`elif command -v apt-get >/dev/null 2>&1; then export DEBIAN_FRONTEND=noninteractive; apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*; ` +
	`elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git; ` +
	`elif command -v yum >/dev/null 2>&1; then yum install -y -q git; ` +
	`else echo "naoki: no supported package manager" >&2; exit 1; fi`

func renderDockerfile(img naokifile.Image) (string, error) {
	if strings.TrimSpace(img.Base) == "" {
		return "", errors.New("codebuild Dockerfile: IMAGE.BASE is required")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "FROM %s\n", strings.TrimSpace(img.Base))
	workdir := strings.TrimSpace(img.Workdir)
	if workdir == "" {
		workdir = "/"
	}
	fmt.Fprintf(&out, "WORKDIR %s\n", workdir)
	for _, pair := range sortedPairs(img.Environment.Arguments) {
		fmt.Fprintf(&out, "ARG %s=%s\n", pair[0], pair[1])
	}
	resolved, _ := naokifile.ResolveVariables(img.Environment, nil)
	for _, pair := range sortedPairs(resolved) {
		fmt.Fprintf(&out, "ENV %s=%s\n", pair[0], pair[1])
	}
	scopes := naokifile.ImageInterpScopes(img.Environment)
	runs, _ := naokifile.FlattenRuns(img.Build, scopes)
	for _, run := range runs {
		fmt.Fprintf(&out, "RUN %s\n", strings.ReplaceAll(strings.TrimSpace(run), "\n", "\\\n"))
	}
	fmt.Fprintf(&out, "RUN %s\n", ensureGitScript)
	out.WriteString("LABEL naoki.fp=\"content-hash\"\n")
	if len(img.Cmd) > 0 {
		encoded, _ := json.Marshal(img.Cmd)
		fmt.Fprintf(&out, "CMD %s\n", encoded)
	}
	return out.String(), nil
}

func sortedPairs(values map[string]string) [][2]string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([][2]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, [2]string{key, values[key]})
	}
	return pairs
}
