package git

import "codara/core/lib/tools"

// RegisterGit adds all git tools to the given sink.
func RegisterGit(sink tools.Sink) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_status",
			Category:    "git",
			Description: "Show working tree status (staged, unstaged, untracked files).",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
			},
		},
		Execute: gitStatus,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_diff",
			Category:    "git",
			Description: "Show diffs: unstaged changes by default. Use staged=true for staged, or provide ref to compare against a commit/branch.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
				{Name: "staged", Type: "boolean", Description: "Show staged (cached) changes instead of unstaged."},
				{Name: "ref", Type: "string", Description: "Compare working tree against this ref (commit, branch, tag)."},
				{Name: "file_path", Type: "string", Description: "Restrict diff to a specific file or directory."},
			},
		},
		Execute: gitDiff,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_log",
			Category:    "git",
			Description: "Show commit history. Returns oneline format by default.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
				{Name: "count", Type: "integer", Description: "Number of commits to show (default: 10, max: 100)."},
				{Name: "oneline", Type: "boolean", Description: "Compact one-line format (default: true)."},
				{Name: "ref", Type: "string", Description: "Branch or ref to show log for."},
				{Name: "file_path", Type: "string", Description: "Show only commits touching this file."},
			},
		},
		Execute: gitLog,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_commit",
			Category:    "git",
			Description: "Stage and commit changes. By default stages all modified/new files. Use file_paths to stage selectively.",
			Parameters: []tools.Param{
				{Name: "message", Type: "string", Description: "Commit message.", Required: true},
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
				{Name: "file_paths", Type: "string", Description: "Space-separated paths to stage (default: stages all with -A)."},
			},
		},
		Execute: gitCommit,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_checkout",
			Category:    "git",
			Description: "Switch branches or create a new branch.",
			Parameters: []tools.Param{
				{Name: "branch", Type: "string", Description: "Branch name to switch to.", Required: true},
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
				{Name: "create", Type: "boolean", Description: "Create the branch if it doesn't exist (git checkout -b)."},
			},
		},
		Execute: gitCheckout,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "git_branch",
			Category:    "git",
			Description: "List branches or delete a branch.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Repository path (default: cwd)."},
				{Name: "delete", Type: "string", Description: "Branch name to delete (uses -d for safe delete)."},
				{Name: "all", Type: "boolean", Description: "Include remote-tracking branches in list."},
			},
		},
		Execute: gitBranch,
	})
}
