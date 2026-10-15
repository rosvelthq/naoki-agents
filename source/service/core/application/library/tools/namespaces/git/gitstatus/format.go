package gitstatus

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
)

type change struct {
	path  string
	state string
}

func formatStatus(porcelain string) string {
	branch, changes := parsePorcelain(porcelain)
	if len(changes) == 0 {
		return "clean"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "changes[%d,]{path,state}:\n", len(changes))
	for _, c := range changes {
		fmt.Fprintf(&b, "  %s,%s\n", core.TOONString(c.path), c.state)
	}
	if branch != "" {
		fmt.Fprintf(&b, "branch: %s\n", core.TOONString(branch))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func parsePorcelain(porcelain string) (string, []change) {
	var branch string
	changes := make([]change, 0)
	for _, line := range strings.Split(strings.TrimSuffix(porcelain, "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			branch = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			continue
		}
		if len(line) < 3 {
			continue
		}
		xy, path := line[:2], strings.TrimSpace(line[3:])
		if xy == "??" {
			changes = append(changes, change{path: path, state: "untracked"})
			continue
		}
		if strings.ContainsAny(xy, "R") {
			if before, after, ok := strings.Cut(path, " -> "); ok {
				_ = before
				path = after
			}
			changes = append(changes, change{path: path, state: "renamed"})
			continue
		}
		switch {
		case strings.ContainsAny(xy, "D"):
			changes = append(changes, change{path: path, state: "deleted"})
		case strings.ContainsAny(xy, "A") || strings.ContainsAny(xy, "C"):
			changes = append(changes, change{path: path, state: "added"})
		default:
			changes = append(changes, change{path: path, state: "modified"})
		}
	}
	return branch, changes
}
