package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseArgs_forwardsDockerFlags(t *testing.T) {
	printArgs, dockerArgs, err := parseArgs([]string{"-print-args", "-t", "repo:tag", "--platform", "linux/arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if !printArgs {
		t.Fatal("expected printArgs")
	}
	if strings.Join(dockerArgs, " ") != "-t repo:tag --platform linux/arm64" {
		t.Fatalf("got %#v", dockerArgs)
	}
}

func TestDockerBuildArgv_noMetaSignatureBuildArg(t *testing.T) {
	argv := dockerBuildArgv([]string{"-t", "repo:tag"})
	joined := strings.Join(argv, " ")
	if strings.Contains(joined, "BUILD_IMPRINT") || strings.Contains(joined, "BUILD_COMMIT=") {
		t.Fatalf("unexpected meta-signature build-args: %q", joined)
	}
	if argv[len(argv)-1] != "." {
		t.Fatalf("expected trailing context ., got %v", argv)
	}
}

func TestWriteGenInit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zz_meta_signature_gen.go")
	if err := writeGenInit(path, "abc123"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, "metaSignatureStatus = 200") {
		t.Fatalf("missing status 200: %s", s)
	}
	if !strings.Contains(s, `metaSignature = "abc123"`) {
		t.Fatalf("missing content: %s", s)
	}
	if !strings.Contains(s, "func init()") {
		t.Fatal("missing init")
	}
}

func TestCollect_smoke(t *testing.T) {
	root, err := gitTopLevel()
	if err != nil {
		t.Fatal(err)
	}
	meta, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if meta.CommitHead == "" || meta.Origin == "" {
		t.Fatalf("incomplete: %+v", meta)
	}
	if !strings.Contains(meta.Author, "<") {
		t.Fatalf("author=%q", meta.Author)
	}
}

func TestResolveOrigin_GHA(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	if got := resolveOrigin(); got != "GHA" {
		t.Fatalf("got %q", got)
	}
}
