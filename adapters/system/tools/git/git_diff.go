package git

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitDiff(p map[string]interface{}) tools.Result {
	dir := params.PStr(p, "path")
	staged := params.PBool(p, "staged")
	ref := params.PStr(p, "ref")
	filePath := params.PStr(p, "file_path")

	args := []string{"diff"}
	if staged {
		args = append(args, "--cached")
	}
	if ref != "" {
		args = append(args, ref)
	}
	if filePath != "" {
		args = append(args, "--", filePath)
	}

	out, err := run(dir, args...)
	if err != nil {
		return tools.Fail("git_diff", "git diff failed: %s", out)
	}
	if out == "" {
		return tools.Ok("git_diff", "no differences")
	}
	return tools.Ok("git_diff", "%s", out)
}
