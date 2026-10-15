package fstools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type writeArgs struct {
	Root    string `json:"root"`
	Reader  string `json:"reader"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

func WriteFile(_ context.Context, raw json.RawMessage) (string, error) {
	var args writeArgs
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	abs, rel, err := resolvePath(args.Root, args.Path, true)
	if err != nil {
		return "", err
	}
	root, _, err := resolvePath(args.Root, args.Root, false)
	if err != nil {
		return "", err
	}
	unlock := lockPath(abs)
	defer unlock()
	var oldLines int
	mode := os.FileMode(0o644)
	existed := false
	if info, statErr := os.Stat(abs); statErr == nil {
		if info.IsDir() {
			return "", fmt.Errorf("path %q: is a directory", rel)
		}
		existed = true
		mode = info.Mode().Perm()
		current, stateErr := stateForFile(abs)
		if stateErr != nil {
			return "", stateErr
		}
		if guardErr := checkStaleWrite(args.Reader, abs, rel, current, true); guardErr != nil {
			return "", guardErr
		}
		if old, readErr := os.ReadFile(abs); readErr == nil {
			oldLines = countLines(string(old))
		}
	} else if !os.IsNotExist(statErr) {
		return "", statErr
	}
	createdDirs, warnings, err := createParents(root, filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	if err := atomicWrite(abs, []byte(args.Content), mode); err != nil {
		return "", err
	}
	staleReads.put(args.Reader, abs, stateForContent([]byte(args.Content)))
	lines := countLines(args.Content)
	var b strings.Builder
	if existed {
		fmt.Fprintf(&b, "overwrote %s · %d lines (was %d)", rel, lines, oldLines)
	} else {
		fmt.Fprintf(&b, "created %s · %d lines · %s", rel, lines, formatBytes(len([]byte(args.Content))))
	}
	if len(createdDirs) > 0 {
		b.WriteString("\nnew directories: ")
		b.WriteString(strings.Join(createdDirs, ", "))
	}
	for _, warning := range warnings {
		b.WriteString("\nwarning: ")
		b.WriteString(warning)
	}
	return b.String(), nil
}

func createParents(root, parent string) ([]string, []string, error) {
	if !within(root, parent) {
		return nil, nil, fmt.Errorf("parent %q escapes root %q", parent, root)
	}
	rel, _ := filepath.Rel(root, parent)
	if rel == "." {
		return nil, nil, nil
	}
	parts := strings.Split(rel, string(filepath.Separator))
	current := root
	var created, warnings []string
	for i, part := range parts {
		next := filepath.Join(current, part)
		if _, err := os.Stat(next); err == nil {
			current = next
			continue
		} else if !os.IsNotExist(err) {
			return nil, nil, err
		}
		entries, _ := os.ReadDir(current)
		for _, sibling := range entries {
			if sibling.IsDir() && nearName(part, sibling.Name()) {
				newRel, _ := filepath.Rel(root, next)
				siblingRel, _ := filepath.Rel(root, filepath.Join(current, sibling.Name()))
				warnings = append(warnings, fmt.Sprintf("created %s/ next to existing %s/ — is this the right place?", filepathSlash(newRel), filepathSlash(siblingRel)))
				break
			}
		}
		if err := os.Mkdir(next, 0o755); err != nil {
			return nil, nil, err
		}
		newRel, _ := filepath.Rel(root, next)
		created = append(created, filepathSlash(newRel)+"/")
		if i == 0 {
			warnings = append(warnings, fmt.Sprintf("new top-level directory %s/", part))
		}
		current = next
	}
	return created, warnings, nil
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".naoki-write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func nearName(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b || strings.TrimSuffix(a, "s") == strings.TrimSuffix(b, "s") {
		return true
	}
	return levenshtein(a, b) <= 2
}

func levenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	prev := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, ca := range ar {
		cur := make([]int, len(br)+1)
		cur[0] = i + 1
		for j, cb := range br {
			cost := 0
			if ca != cb {
				cost = 1
			}
			cur[j+1] = min(cur[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = cur
	}
	return prev[len(br)]
}

func formatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
