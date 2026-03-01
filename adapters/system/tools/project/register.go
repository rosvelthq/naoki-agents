package project

import "codara/core/lib/tools"

// RegisterProject adds project-awareness tools to the given sink.
func RegisterProject(sink tools.Sink) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "project_info",
			Category:    "project",
			Description: "Detect and read project configuration files (go.mod, package.json, Cargo.toml, pyproject.toml, etc.). Returns file contents for each detected config.",
			Parameters: []tools.Param{
				{Name: "path", Type: "string", Description: "Project root directory (default: cwd)."},
			},
		},
		Execute: projectInfo,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "environment_info",
			Category:    "project",
			Description: "Return OS, architecture, and detected runtime versions (Go, Node, Python, Rust, Java, etc.).",
			Parameters:  []tools.Param{},
		},
		Execute: environmentInfo,
	})
}
