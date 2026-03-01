package git

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitBranch(p map[string]interface{}) tools.Result {
	dir := params.PStr(p, "path")
	deleteName := params.PStr(p, "delete")
	all := params.PBool(p, "all")

	if deleteName != "" {
		out, err := run(dir, "branch", "-d", deleteName)
		if err != nil {
			return tools.Fail("git_branch", "git branch -d failed: %s", out)
		}
		return tools.Ok("git_branch", "%s", out)
	}

	args := []string{"branch"}
	if all {
		args = append(args, "-a")
	}
	out, err := run(dir, args...)
	if err != nil {
		return tools.Fail("git_branch", "git branch failed: %s", out)
	}
	if out == "" {
		return tools.Ok("git_branch", "no branches")
	}
	return tools.Ok("git_branch", "%s", out)
}
