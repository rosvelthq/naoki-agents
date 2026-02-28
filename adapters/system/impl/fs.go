package impl

import (
	"os"

	"codara/core/domain"
	"codara/core/ports"
)

// RegisterFilesystem registers read_file and write_file with the registry.
func RegisterFilesystem(r ports.ToolRegistry) {
	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "read_file",
			Category:    "filesystem",
			Description: "Read a file and return its contents.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "File path (absolute or relative to cwd).", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) domain.ToolResult {
			path := domain.PStr(p, "path")
			data, err := os.ReadFile(path)
			if err != nil {
				return domain.Fail("read_file", "cannot read %s: %v", path, err)
			}
			return domain.Ok("read_file", "%s", string(data))
		},
	})

	r.Register(domain.Tool{
		Spec: domain.ToolSpec{
			Name:        "write_file",
			Category:    "filesystem",
			Description: "Create or overwrite a file with the given content.",
			Parameters: []domain.ParamSpec{
				{Name: "path", Type: "string", Description: "Destination file path.", Required: true},
				{Name: "content", Type: "string", Description: "Full file content to write.", Required: true},
			},
		},
		Execute: func(p map[string]interface{}) domain.ToolResult {
			path := domain.PStr(p, "path")
			content := domain.PStr(p, "content")
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				return domain.Fail("write_file", "cannot write %s: %v", path, err)
			}
			return domain.Ok("write_file", "wrote %s (%d bytes)", path, len(content))
		},
	})
}
