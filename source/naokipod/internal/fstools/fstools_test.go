package fstools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGrepLiteralDefaultsToIgnoreCase(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "src", "form.tsx"), `<span>AGREGAR PRODUCTO MANUALMENTE</span>`)
	out, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "Agregar producto manualmente", "literal": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "src/form.tsx") || !strings.Contains(out, "ignore_case") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestFindDoubleStarAndPagination(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"src/a.tsx", "src/nested/b.tsx", "src/no.ts", "other/c.tsx"} {
		writeTestFile(t, filepath.Join(root, name), name)
	}
	out, err := FindFiles(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "src/**/*.tsx", "sort": "name", "limit": 1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "src/a.tsx") || strings.Contains(out, "other/c.tsx") || !strings.Contains(out, "has_more: true") || !strings.Contains(out, "next: offset=1") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestIgnoreDirectoriesReportedAndNegationMatchesGitSemantics(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".gitignore"), "node_modules/\n.next/\n*.log\n!important.log\n")
	writeTestFile(t, filepath.Join(root, "node_modules", "dep.js"), "needle")
	writeTestFile(t, filepath.Join(root, ".next", "build.js"), "needle")
	writeTestFile(t, filepath.Join(root, "debug.log"), "needle")
	writeTestFile(t, filepath.Join(root, "important.log"), "needle")
	out, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "needle", "literal": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "important.log") || strings.Contains(out, "debug.log") {
		t.Fatalf("negation output:\n%s", out)
	}
	if !strings.Contains(out, "node_modules/") || !strings.Contains(out, ".next/") || !strings.Contains(out, "omitted:") {
		t.Fatalf("omitted output:\n%s", out)
	}
}

func TestNestedGitignoreAnchoringAndGlobForms(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".gitignore"), "/root-only.txt\ncache/**/tmp?.[ch]\n")
	writeTestFile(t, filepath.Join(root, ".git", "info", "exclude"), "info-only.txt\n")
	writeTestFile(t, filepath.Join(root, "src", ".gitignore"), "/generated/\n*.bak\n!keep.bak\n")
	for _, name := range []string{
		"root-only.txt", "src/root-only.txt", "info-only.txt",
		"cache/a/b/tmp1.c", "cache/tmp2.h", "cache/tmp20.c",
		"src/generated/out.go", "src/nested/drop.bak", "src/nested/keep.bak", "src/ok.go",
	} {
		writeTestFile(t, filepath.Join(root, name), "needle")
	}
	out, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": filepath.Join(root, "src"), "pattern": "needle", "literal": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "src/root-only.txt") || !strings.Contains(out, "src/nested/keep.bak") || !strings.Contains(out, "src/ok.go") {
		t.Fatalf("expected visible files:\n%s", out)
	}
	if strings.Contains(out, "src/generated/out.go") || strings.Contains(out, "src/nested/drop.bak") {
		t.Fatalf("nested ignore failed:\n%s", out)
	}
	rootOut, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "needle", "literal": true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"root-only.txt", "info-only.txt", "cache/a/b/tmp1.c", "cache/tmp2.h"} {
		if strings.Contains("\n"+rootOut+"\n", "\n"+hidden+"\n") {
			t.Fatalf("%s should be ignored:\n%s", hidden, rootOut)
		}
	}
	if !strings.Contains(rootOut, "cache/tmp20.c") {
		t.Fatalf("? or character class matched too broadly:\n%s", rootOut)
	}
}

func TestReadLargeFileUsesLineWindow(t *testing.T) {
	root := t.TempDir()
	var content strings.Builder
	for i := 1; i <= 3000; i++ {
		content.WriteString("line\n")
	}
	path := filepath.Join(root, "large.txt")
	writeTestFile(t, path, content.String())
	out, err := ReadFile(context.Background(), args(map[string]any{
		"root": root, "path": path, "offset": 2001, "limit": 2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "lines 2001-2002 of 3000") || !strings.Contains(out, "  2001\tline") || !strings.Contains(out, "next: offset=2003") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestReadMissingFileSuggestsRelativeBasenameMatches(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "src", "page.tsx"), "ok\n")
	out, err := ReadFile(context.Background(), args(map[string]any{
		"root": root, "path": filepath.Join(root, "missing", "page.tsx"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "not found: missing/page.tsx") || !strings.Contains(out, "src/page.tsx") || strings.Contains(out, root) {
		t.Fatalf("output:\n%s", out)
	}
}

func TestWriteCreatesNestedDirectoriesAndWarnsNearMiss(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src", "components"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "src", "component", "layout", "Nav.tsx")
	out, err := WriteFile(context.Background(), args(map[string]any{"root": root, "path": path, "content": "one\ntwo\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "new directories: src/component/, src/component/layout/") || !strings.Contains(out, "next to existing src/components/") {
		t.Fatalf("output:\n%s", out)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "one\ntwo\n" {
		t.Fatalf("file=%q err=%v", got, err)
	}
}

func TestEditWhitespaceClosestAndBatchIsAtomic(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "x.tsx")
	writeTestFile(t, path, "const value = {\n  a: 1,\n};\n")
	_, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "path": path, "old_text": "const value = {\na: 1,\n};", "new_text": "x",
	}))
	if err == nil || !strings.Contains(err.Error(), "whitespace differs") || !strings.Contains(err.Error(), "     1\t") {
		t.Fatalf("err=%v", err)
	}
	_, err = EditFile(context.Background(), args(map[string]any{
		"root": root, "path": path,
		"edits": []map[string]any{
			{"old_text": "a: 1", "new_text": "a: 2"},
			{"old_text": "missing", "new_text": "never"},
		},
	}))
	if err == nil {
		t.Fatal("expected second edit to fail")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "const value = {\n  a: 1,\n};\n" {
		t.Fatalf("partial edit was written: %q", got)
	}
}

func TestPathEscapeAndSymlinkEscapeRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	_, err := WriteFile(context.Background(), args(map[string]any{
		"root": root, "path": filepath.Join(root, "..", "escape.txt"), "content": "x",
	}))
	if err == nil || !strings.Contains(err.Error(), "escapes root") {
		t.Fatalf("parent escape err=%v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	_, err = WriteFile(context.Background(), args(map[string]any{
		"root": root, "path": filepath.Join(root, "link", "escape.txt"), "content": "x",
	}))
	if err == nil || !strings.Contains(err.Error(), "through a symlink") {
		t.Fatalf("symlink escape err=%v", err)
	}
}

func TestInvalidRegexHintBinarySkipAndDeadlinePartial(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "binary.bin"), "needle\x00data")
	writeTestFile(t, filepath.Join(root, "large.txt"), strings.Repeat("needle\n", searchFileLimit/7+2))
	_, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "[",
	}))
	if err == nil || !strings.Contains(err.Error(), `use "literal": true`) {
		t.Fatalf("err=%v", err)
	}
	out, err := Grep(context.Background(), args(map[string]any{
		"root": root, "path": root, "pattern": "needle", "literal": true,
	}))
	if err != nil || !strings.Contains(out, "skipped: 1 binary, 1 large") {
		t.Fatalf("out=%q err=%v", out, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out, err = FindFiles(ctx, args(map[string]any{
		"root": root, "path": root, "pattern": "*", "sort": "name",
	}))
	if err != nil || !strings.Contains(out, "partial: true") || !strings.Contains(out, "context canceled") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestStaleEditShowsDiffThenAllowsRetry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "src", "app", "page.tsx")
	before := strings.Repeat("unchanged\n", 39) + "<h1>Hola</h1>\n<p>keep</p>\n"
	current := strings.Repeat("unchanged\n", 39) + "<h1>Bienvenido</h1>\n<p>keep</p>\n"
	writeTestFile(t, path, before)
	if _, err := ReadFile(context.Background(), args(map[string]any{"root": root, "reader": "agent-a", "path": path})); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, current)
	_, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": path, "old_text": "<p>keep</p>", "new_text": "<p>edited</p>",
	}))
	if err == nil || !strings.Contains(err.Error(), "changed since you read it (lines 40)") || !strings.Contains(err.Error(), "-  <h1>Hola</h1>") || !strings.Contains(err.Error(), "+  <h1>Bienvenido</h1>") {
		t.Fatalf("err=%v", err)
	}
	if _, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": path, "old_text": "<p>keep</p>", "new_text": "<p>edited</p>",
	})); err != nil {
		t.Fatalf("retry: %v", err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "<p>edited</p>") {
		t.Fatalf("content=%q", got)
	}
}

func TestStaleGuardOwnWriteUnreadWriteAndEdit(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "existing.txt")
	writeTestFile(t, existing, "before\n")
	_, err := WriteFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": existing, "content": "overwrite\n",
	}))
	if err == nil || !strings.Contains(err.Error(), "have not read it") {
		t.Fatalf("unread overwrite err=%v", err)
	}
	newPath := filepath.Join(root, "new.txt")
	if _, err := WriteFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": newPath, "content": "one\n",
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": newPath, "old_text": "one", "new_text": "two",
	})); err != nil {
		t.Fatalf("own write should be current: %v", err)
	}
	if _, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-b", "path": existing, "old_text": "before", "new_text": "after",
	})); err != nil {
		t.Fatalf("edit without read should be guarded by old_text uniqueness: %v", err)
	}
}

func TestStaleGuardLargeFileUsesHashOnlyMessage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "large.txt")
	writeTestFile(t, path, strings.Repeat("a", staleSnapshotLimit+1)+"\nneedle\n")
	if _, err := ReadFile(context.Background(), args(map[string]any{"root": root, "reader": "agent-a", "path": path, "limit": 1})); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, strings.Repeat("b", staleSnapshotLimit+1)+"\nneedle\n")
	_, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": path, "old_text": "needle", "new_text": "edited",
	}))
	if err == nil || !strings.Contains(err.Error(), "snapshot was not retained for this large file") || !strings.Contains(err.Error(), "Re-read it") {
		t.Fatalf("err=%v", err)
	}
}

func TestStaleGuardConcurrentReadersAllowOnlyOneEdit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "shared.txt")
	writeTestFile(t, path, "value=old\n")
	for _, reader := range []string{"agent-a", "agent-b"} {
		if _, err := ReadFile(context.Background(), args(map[string]any{"root": root, "reader": reader, "path": path})); err != nil {
			t.Fatal(err)
		}
	}
	results := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for _, reader := range []string{"agent-a", "agent-b"} {
		go func(reader string) {
			defer ready.Done()
			_, err := EditFile(context.Background(), args(map[string]any{
				"root": root, "reader": reader, "path": path, "old_text": "value=old", "new_text": "value=" + reader,
			}))
			results <- err
		}(reader)
	}
	ready.Wait()
	close(results)
	succeeded, stale := 0, 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if strings.Contains(err.Error(), "changed since you read it") {
			stale++
		} else {
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
	if succeeded != 1 || stale != 1 {
		t.Fatalf("succeeded=%d stale=%d", succeeded, stale)
	}
}

func TestStaleGuardEvictionDisablesRecord(t *testing.T) {
	original := staleReads
	store := newStaleStore()
	now := time.Now()
	store.now = func() time.Time { return now }
	staleReads = store
	t.Cleanup(func() { staleReads = original })

	root := t.TempDir()
	path := filepath.Join(root, "x.txt")
	writeTestFile(t, path, "old\n")
	if _, err := ReadFile(context.Background(), args(map[string]any{"root": root, "reader": "agent-a", "path": path})); err != nil {
		t.Fatal(err)
	}
	payload := []byte(strings.Repeat("x", staleSnapshotLimit))
	for i := 0; i < 130; i++ {
		store.put("filler", fmt.Sprintf("/filler/%d", i), stateForContent(payload))
	}
	writeTestFile(t, path, "external\n")
	if _, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-a", "path": path, "old_text": "external", "new_text": "edited",
	})); err != nil {
		t.Fatalf("evicted record should not reject edit: %v", err)
	}
	path = filepath.Join(root, "ttl.txt")
	writeTestFile(t, path, "old\n")
	if _, err := ReadFile(context.Background(), args(map[string]any{"root": root, "reader": "agent-b", "path": path})); err != nil {
		t.Fatal(err)
	}
	now = now.Add(staleCacheTTL + time.Second)
	writeTestFile(t, path, "external\n")
	if _, err := EditFile(context.Background(), args(map[string]any{
		"root": root, "reader": "agent-b", "path": path, "old_text": "external", "new_text": "edited",
	})); err != nil {
		t.Fatalf("expired record should not reject edit: %v", err)
	}
}

func args(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
