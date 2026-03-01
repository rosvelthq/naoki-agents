package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

// configFiles are the well-known project config files we detect, ordered by ecosystem.
var configFiles = []string{
	"go.mod",
	"go.sum",
	"package.json",
	"tsconfig.json",
	"Cargo.toml",
	"pyproject.toml",
	"setup.py",
	"requirements.txt",
	"Pipfile",
	"pom.xml",
	"build.gradle",
	"Makefile",
	"Dockerfile",
	"docker-compose.yml",
	"docker-compose.yaml",
	".env.example",
}

const maxConfigBytes = 8 * 1024

func projectInfo(p map[string]interface{}) tools.Result {
	dir := params.PStr(p, "path")
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return tools.Fail("project_info", "cannot determine cwd: %v", err)
		}
	}

	var b strings.Builder
	found := 0
	for _, name := range configFiles {
		full := filepath.Join(dir, name)
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		found++
		content := string(data)
		if len(data) > maxConfigBytes {
			content = content[:maxConfigBytes] + "\n... (truncated)"
		}
		b.WriteString(fmt.Sprintf("── %s ──\n%s\n\n", name, strings.TrimSpace(content)))
	}

	if found == 0 {
		return tools.Ok("project_info", "no recognized config files found in %s", dir)
	}
	return tools.Ok("project_info", "%s", strings.TrimSpace(b.String()))
}
