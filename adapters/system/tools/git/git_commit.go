package git

import (
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitCommit(p map[string]interface{}) tools.Result {
	msg := params.PStr(p, "message")
	if msg == "" {
		return tools.Fail("git_commit", "commit message is required")
	}
	dir := params.PStr(p, "path")
	filePaths := params.PStr(p, "file_paths")

	if filePaths != "" {
		paths := strings.Fields(filePaths)
		addArgs := append([]string{"add"}, paths...)
		if out, err := run(dir, addArgs...); err != nil {
			return tools.Fail("git_commit", "git add failed: %s", out)
		}
	} else {
		if out, err := run(dir, "add", "-A"); err != nil {
			return tools.Fail("git_commit", "git add -A failed: %s", out)
		}
	}

	out, err := run(dir, "commit", "-m", msg)
	if err != nil {
		return tools.Fail("git_commit", "git commit failed: %s", out)
	}
	return tools.Ok("git_commit", "%s", out)
}
