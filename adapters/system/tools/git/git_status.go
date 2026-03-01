package git

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitStatus(p map[string]interface{}) tools.Result {
	dir := params.PStr(p, "path")
	out, err := run(dir, "status", "--short", "--branch")
	if err != nil {
		return tools.Fail("git_status", "git status failed: %s", out)
	}
	if out == "" {
		return tools.Ok("git_status", "clean working tree")
	}
	return tools.Ok("git_status", "%s", out)
}
