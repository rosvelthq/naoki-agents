package git

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitCheckout(p map[string]interface{}) tools.Result {
	branch := params.PStr(p, "branch")
	if branch == "" {
		return tools.Fail("git_checkout", "branch name is required")
	}
	dir := params.PStr(p, "path")
	create := params.PBool(p, "create")

	args := []string{"checkout"}
	if create {
		args = append(args, "-b")
	}
	args = append(args, branch)

	out, err := run(dir, args...)
	if err != nil {
		return tools.Fail("git_checkout", "git checkout failed: %s", out)
	}
	if out == "" {
		return tools.Ok("git_checkout", "switched to branch %q", branch)
	}
	return tools.Ok("git_checkout", "%s", out)
}
