package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	root, err := gitTopLevel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "check-secrets: not a git repository (or git missing): %v\n", err)
		os.Exit(1)
	}

	if err := RunChecks(root); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("OK: no PEM blocks or .env secrets in git index")
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

// pemArmorLine matches a PEM private-key armor header line (BEGIN … PRIVATE KEY … END pattern).
// String literals are split across lines so this source file cannot match the pattern itself
// (Go regexp "." does not match newlines, so the concatenation cannot be bridged).
var pemArmorLine = regexp.MustCompile(
	"-----BEGIN" +
		`.*` +
		"PRIVATE KEY-----",
)

// RunChecks validates the git index at repoRoot for accidental secret material.
func RunChecks(repoRoot string) error {
	repoRoot = filepath.Clean(repoRoot)
	if err := checkTrackedKeyExtensions(repoRoot); err != nil {
		return err
	}
	files, err := gitLsFiles(repoRoot)
	if err != nil {
		return err
	}
	if err := checkTrackedDotEnv(files); err != nil {
		return err
	}
	if err := checkPEMArmorInTrackedFiles(repoRoot, files); err != nil {
		return err
	}
	return nil
}

func checkTrackedKeyExtensions(repoRoot string) error {
	out, err := exec.Command("git", "-C", repoRoot, "ls-files", "-z", "--", "*.pem", "*.key").Output()
	if err != nil {
		return fmt.Errorf("git ls-files *.pem *.key: %w", err)
	}
	paths := splitNull(out)
	if len(paths) == 0 {
		return nil
	}
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return fmt.Errorf("tracked *.pem or *.key files found — keep keys outside the repo:\n%s", b.String())
}

func checkTrackedDotEnv(files []string) error {
	for _, f := range files {
		if filepath.Base(f) == ".env" {
			return fmt.Errorf("tracked file must not be a secrets .env: %s", f)
		}
	}
	return nil
}

func checkPEMArmorInTrackedFiles(repoRoot string, files []string) error {
	for _, f := range files {
		if strings.HasSuffix(f, ".md") {
			continue
		}
		if f == ".cursor" || strings.HasPrefix(f, ".cursor/") {
			continue
		}
		full := filepath.Join(repoRoot, filepath.FromSlash(f))
		data, err := os.ReadFile(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("read %s: %w", f, err)
		}
		if pemArmorLine.Match(data) {
			return fmt.Errorf("PEM private-key armor found in tracked file %s", f)
		}
	}
	return nil
}

func gitLsFiles(repoRoot string) ([]string, error) {
	cmd := exec.Command("git", "-C", repoRoot, "-c", "core.quotepath=false", "ls-files", "-z")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	return splitNull(out), nil
}

func splitNull(b []byte) []string {
	b = bytes.TrimSuffix(b, []byte{0})
	if len(b) == 0 {
		return nil
	}
	parts := bytes.Split(b, []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}
