package fs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultSkipDirs(t *testing.T) {
	filter := NewIgnoreFilter(t.TempDir(), nil)

	for _, dir := range []string{".git", "node_modules", ".worktrees", "vendor", "__pycache__"} {
		if !filter.ShouldSkipDir(dir, dir) {
			t.Errorf("expected %q to be skipped", dir)
		}
	}

	if filter.ShouldSkipDir("src", "src") {
		t.Error("src should not be skipped")
	}
}

func TestGitignorePatterns(t *testing.T) {
	root := t.TempDir()

	writeFile(t, root, ".gitignore", "*.log\nbuild/\ndist/\n")
	writeFile(t, root, "app.go", "package main")
	writeFile(t, root, "debug.log", "some log")
	mkdirAll(t, root, "build")
	writeFile(t, root, "build/output.js", "compiled")
	mkdirAll(t, root, "src")
	writeFile(t, root, "src/main.go", "package main")

	filter := NewIgnoreFilter(root, nil)

	if !filter.ShouldSkipFile("debug.log", "debug.log") {
		t.Error("*.log should be ignored")
	}
	if filter.ShouldSkipFile("app.go", "app.go") {
		t.Error("app.go should not be ignored")
	}
	if !filter.ShouldSkipDir("build", "build") {
		t.Error("build/ should be ignored")
	}
	if !filter.ShouldSkipDir("dist", "dist") {
		t.Error("dist/ should be ignored")
	}
	if filter.ShouldSkipDir("src", "src") {
		t.Error("src/ should not be ignored")
	}
}

func TestSubdirectoryGitignore(t *testing.T) {
	root := t.TempDir()

	mkdirAll(t, root, "pkg")
	writeFile(t, root, "pkg/.gitignore", "generated.go\n")
	writeFile(t, root, "pkg/real.go", "package pkg")
	writeFile(t, root, "pkg/generated.go", "// generated")

	filter := NewIgnoreFilter(root, nil)
	filter.EnterDir(filepath.Join(root, "pkg"))

	if !filter.ShouldSkipFile("generated.go", "pkg/generated.go") {
		t.Error("pkg/generated.go should be ignored by pkg/.gitignore")
	}
	if filter.ShouldSkipFile("real.go", "pkg/real.go") {
		t.Error("pkg/real.go should not be ignored")
	}
	// The subdirectory rule should not affect root-level files with the same name.
	if filter.ShouldSkipFile("generated.go", "generated.go") {
		t.Error("root generated.go should not be ignored by pkg/.gitignore")
	}
}

func TestNegation(t *testing.T) {
	root := t.TempDir()

	writeFile(t, root, ".gitignore", "*.log\n!important.log\n")
	writeFile(t, root, "debug.log", "debug")
	writeFile(t, root, "important.log", "keep this")

	filter := NewIgnoreFilter(root, nil)

	if !filter.ShouldSkipFile("debug.log", "debug.log") {
		t.Error("debug.log should be ignored")
	}
	if filter.ShouldSkipFile("important.log", "important.log") {
		t.Error("important.log should NOT be ignored (negation)")
	}
}

func TestDoublestarPatterns(t *testing.T) {
	root := t.TempDir()

	writeFile(t, root, ".gitignore", "**/temp\nout/**\nfoo/**/bar.txt\n")

	filter := NewIgnoreFilter(root, nil)

	// **/temp matches at any depth
	if !filter.ShouldSkipFile("temp", "temp") {
		t.Error("root temp should match **/temp")
	}
	if !filter.ShouldSkipFile("temp", "a/b/temp") {
		t.Error("a/b/temp should match **/temp")
	}

	// out/** matches everything under out
	if !filter.ShouldSkipFile("file.txt", "out/file.txt") {
		t.Error("out/file.txt should match out/**")
	}
	if !filter.ShouldSkipFile("deep.txt", "out/sub/deep.txt") {
		t.Error("out/sub/deep.txt should match out/**")
	}

	// foo/**/bar.txt
	if !filter.ShouldSkipFile("bar.txt", "foo/bar.txt") {
		t.Error("foo/bar.txt should match foo/**/bar.txt")
	}
	if !filter.ShouldSkipFile("bar.txt", "foo/x/bar.txt") {
		t.Error("foo/x/bar.txt should match foo/**/bar.txt")
	}
	if !filter.ShouldSkipFile("bar.txt", "foo/x/y/bar.txt") {
		t.Error("foo/x/y/bar.txt should match foo/**/bar.txt")
	}
}

func TestExcludeParameter(t *testing.T) {
	root := t.TempDir()

	filter := NewIgnoreFilter(root, []string{"*.min.js", "test/*"})

	if !filter.ShouldSkipFile("app.min.js", "app.min.js") {
		t.Error("*.min.js exclude should match")
	}
	if !filter.ShouldSkipFile("foo.go", "test/foo.go") {
		t.Error("test/* exclude should match")
	}
	if filter.ShouldSkipFile("app.js", "app.js") {
		t.Error("app.js should not match excludes")
	}
}

func TestWalkWithFilter(t *testing.T) {
	root := t.TempDir()

	// Set up directory structure
	writeFile(t, root, ".gitignore", "*.log\n")
	mkdirAll(t, root, ".git/objects")
	writeFile(t, root, ".git/HEAD", "ref: refs/heads/main")
	mkdirAll(t, root, "node_modules/pkg")
	writeFile(t, root, "node_modules/pkg/index.js", "module.exports = {}")
	writeFile(t, root, "main.go", "package main")
	writeFile(t, root, "debug.log", "log data")
	mkdirAll(t, root, "src")
	writeFile(t, root, "src/app.go", "package src")

	var visited []string
	err := walkWithFilter(root, root, nil, context.Background(),
		func(path, relPath string, d os.DirEntry) error {
			visited = append(visited, relPath)
			return nil
		})
	if err != nil {
		t.Fatalf("walkWithFilter error: %v", err)
	}

	// Should include
	assertContains(t, visited, "main.go")
	assertContains(t, visited, "src/app.go")

	// Should NOT include
	assertNotContains(t, visited, ".git/HEAD")
	assertNotContains(t, visited, ".git/objects")
	assertNotContains(t, visited, "node_modules/pkg/index.js")
	assertNotContains(t, visited, "debug.log")
}

func TestWalkWithFilterExcludes(t *testing.T) {
	root := t.TempDir()

	writeFile(t, root, "main.go", "package main")
	writeFile(t, root, "main_test.go", "package main")
	mkdirAll(t, root, "testdata")
	writeFile(t, root, "testdata/fixture.json", "{}")

	var visited []string
	err := walkWithFilter(root, root, []string{"*_test.go", "testdata"}, context.Background(),
		func(path, relPath string, d os.DirEntry) error {
			visited = append(visited, relPath)
			return nil
		})
	if err != nil {
		t.Fatalf("walkWithFilter error: %v", err)
	}

	assertContains(t, visited, "main.go")
	assertNotContains(t, visited, "main_test.go")
	assertNotContains(t, visited, "testdata/fixture.json")
}

func TestParseExcludes(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"", 0},
		{"*.log", 1},
		{"*.log, test/*, *.min.js", 3},
		{" , , ", 0},
	}
	for _, tt := range tests {
		got := parseExcludes(tt.input)
		if len(got) != tt.want {
			t.Errorf("parseExcludes(%q) = %d items, want %d", tt.input, len(got), tt.want)
		}
	}
}

// helpers

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdirAll(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
		t.Fatal(err)
	}
}

func assertContains(t *testing.T, slice []string, item string) {
	t.Helper()
	for _, s := range slice {
		if s == item {
			return
		}
	}
	t.Errorf("expected %v to contain %q", slice, item)
}

func assertNotContains(t *testing.T, slice []string, item string) {
	t.Helper()
	for _, s := range slice {
		if s == item {
			t.Errorf("expected %v to NOT contain %q", slice, item)
			return
		}
	}
}
