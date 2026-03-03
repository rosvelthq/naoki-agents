package user

import (
	"fmt"
	"os"
	"os/exec"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func showDiff(p map[string]interface{}) tools.Result {
	original := params.PStr(p, "original")
	modified := params.PStr(p, "modified")
	filename := params.PStr(p, "filename")
	if filename == "" {
		filename = "file"
	}

	if original == modified {
		return tools.Ok("show_diff", "no differences")
	}

	oldFile, err := os.CreateTemp("", "codara-diff-old-*")
	if err != nil {
		return tools.Fail("show_diff", "failed to create temp file: %v", err)
	}
	defer os.Remove(oldFile.Name())

	newFile, err := os.CreateTemp("", "codara-diff-new-*")
	if err != nil {
		return tools.Fail("show_diff", "failed to create temp file: %v", err)
	}
	defer os.Remove(newFile.Name())

	if _, err := fmt.Fprint(oldFile, original); err != nil {
		return tools.Fail("show_diff", "failed to write original: %v", err)
	}
	oldFile.Close()

	if _, err := fmt.Fprint(newFile, modified); err != nil {
		return tools.Fail("show_diff", "failed to write modified: %v", err)
	}
	newFile.Close()

	cmd := exec.Command("diff", "-u",
		"--label", "a/"+filename,
		"--label", "b/"+filename,
		oldFile.Name(), newFile.Name(),
	)
	out, err := cmd.Output()
	// diff exits 1 when files differ (expected), 2+ on error.
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return tools.Ok("show_diff", "%s", string(out))
		}
		return tools.Fail("show_diff", "diff command failed: %v", err)
	}

	if len(out) == 0 {
		return tools.Ok("show_diff", "no differences")
	}
	return tools.Ok("show_diff", "%s", string(out))
}
