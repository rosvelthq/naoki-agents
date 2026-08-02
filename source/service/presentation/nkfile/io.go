package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The documented source runner uses `go run -C <nkfile-module>`. Go changes the
// child process cwd for that command but preserves the shell's PWD. Restore it
// so relative service roots keep the same meaning as an installed nkfile binary.
func restoreInvocationDir() error {
	pwd := strings.TrimSpace(os.Getenv("PWD"))
	if pwd == "" || !filepath.IsAbs(pwd) {
		return nil
	}
	info, err := os.Stat(pwd)
	if err != nil || !info.IsDir() {
		return nil
	}
	current, err := os.Getwd()
	if err != nil {
		return err
	}
	if filepath.Clean(current) == filepath.Clean(pwd) {
		return nil
	}
	return os.Chdir(pwd)
}

func readInput(path string) ([]byte, string, error) {
	if path == "" || path == "-" {
		b, err := io.ReadAll(os.Stdin)
		return b, "-", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, path, err
	}
	return b, path, nil
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
