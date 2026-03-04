package lsp

import (
	"os"
	"path/filepath"
	"strings"
)

// DetectLanguage returns the LSP language id for the project at rootDir, or for the file at path.
// Prefers project config (go.mod, package.json, etc.); falls back to file extension.
func DetectLanguage(rootDir, path string) string {
	// Project-level detection
	if rootDir != "" {
		if _, err := os.Stat(filepath.Join(rootDir, "go.mod")); err == nil {
			return "go"
		}
		if b, err := os.ReadFile(filepath.Join(rootDir, "package.json")); err == nil {
			s := string(b)
			if strings.Contains(s, "typescript") || strings.Contains(s, "ts-node") {
				return "typescript"
			}
			return "javascript"
		}
		if _, err := os.Stat(filepath.Join(rootDir, "pyrightconfig.json")); err == nil {
			return "python"
		}
		if _, err := os.Stat(filepath.Join(rootDir, "pyproject.toml")); err == nil {
			return "python"
		}
		if _, err := os.Stat(filepath.Join(rootDir, "requirements.txt")); err == nil {
			return "python"
		}
		if _, err := os.Stat(filepath.Join(rootDir, "Cargo.toml")); err == nil {
			return "rust"
		}
	}

	// File extension fallback
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".py", ".pyi":
		return "python"
	case ".rs":
		return "rust"
	default:
		return ""
	}
}
