package git

import (
	"fmt"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func gitLog(p map[string]interface{}) tools.Result {
	dir := params.PStr(p, "path")
	count := params.PInt(p, "count", 10)
	if count < 1 {
		count = 1
	}
	if count > 100 {
		count = 100
	}

	oneline := true
	if v, ok := p["oneline"]; ok && v != nil {
		oneline = params.PBool(p, "oneline")
	}

	ref := params.PStr(p, "ref")
	filePath := params.PStr(p, "file_path")

	args := []string{"log", fmt.Sprintf("-n%d", count)}
	if oneline {
		args = append(args, "--oneline")
	}
	if ref != "" {
		args = append(args, ref)
	}
	if filePath != "" {
		args = append(args, "--", filePath)
	}

	out, err := run(dir, args...)
	if err != nil {
		return tools.Fail("git_log", "git log failed: %s", out)
	}
	if out == "" {
		return tools.Ok("git_log", "no commits")
	}
	return tools.Ok("git_log", "%s", out)
}
