package tools

import (
	"os"

	"codara/core"
)

// RegisterFilesystem registers read_file and write_file with the registry.
func RegisterFilesystem(r core.ToolRegistry) {
	r.Register(core.Tool{
		Spec: core.ToolSpec{
			Name:        "read_file",
			Category:    "filesystem",
			Description: "Read a file and return its contents.",
			Parameters: []core.ParamSpec{
				{Name: "path", Type: "string", Description: "File path (absolute or relative to cwd).", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) core.ToolResult {
			path := core.PStr(p, "path")
			data, err := os.ReadFile(path)
			if err != nil {
				return core.Fail("read_file", "cannot read %s: %v", path, err)
			}
			return core.Ok("read_file", "%s", string(data))
		},
	})

	r.Register(core.Tool{
		Spec: core.ToolSpec{
			Name:        "write_file",
			Category:    "filesystem",
			Description: "Create or overwrite a file with the given content.",
			Parameters: []core.ParamSpec{
				{Name: "path", Type: "string", Description: "Destination file path.", Required: true},
				{Name: "content", Type: "string", Description: "Full file content to write.", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) core.ToolResult {
			path := core.PStr(p, "path")
			content := core.PStr(p, "content")
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				return core.Fail("write_file", "cannot write %s: %v", path, err)
			}
			return core.Ok("write_file", "wrote %s (%d bytes)", path, len(content))
		},
	})
}
