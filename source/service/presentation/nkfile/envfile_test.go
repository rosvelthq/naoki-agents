package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvAndMerge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "# comment\nFOO=bar\nexport BAZ=qux\nQUOTED=\"hello world\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadEnvSources([]string{path}, []string{"FOO=override", "NEW=1"})
	if err != nil {
		t.Fatal(err)
	}
	if got["FOO"] != "override" || got["BAZ"] != "qux" || got["QUOTED"] != "hello world" || got["NEW"] != "1" {
		t.Fatalf("got %#v", got)
	}
}
