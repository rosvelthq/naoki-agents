package main

import (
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

func TestSanitizeLDFlag(t *testing.T) {
	got := sanitizeLDFlag("  Minor Rosvelt  ")
	if got != "Minor_Rosvelt" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveOrigin_GHA(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("BUILD_ORIGIN", "ignored")
	if got := resolveOrigin(); got != "GHA" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveOrigin_override(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("BUILD_ORIGIN", "laptop-ci")
	if got := resolveOrigin(); got != "laptop-ci" {
		t.Fatalf("got %q", got)
	}
}

func TestDockerBuildArgv_defaults(t *testing.T) {
	meta := Meta{
		Commit: "abc", Branch: "dev", Author: "A/a@b.c",
		BuiltAt: "2026-01-01T00:00:00Z", Origin: "GHA", DirtyWorktree: "false",
	}
	argv := dockerBuildArgv(meta, []string{"-t", "repo:tag"})
	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"BUILD_COMMIT=abc",
		"BUILD_ORIGIN=GHA",
		"BUILD_DIRTY_WORKTREE=false",
		"--platform linux/amd64",
		"-f Dockerfile",
		"-t repo:tag",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	if argv[len(argv)-1] != "." {
		t.Fatalf("expected trailing context ., got %v", argv)
	}
}

func TestDockerBuildArgv_respectsUserPlatformFileContext(t *testing.T) {
	meta := Meta{Commit: "c", DirtyWorktree: "true"}
	argv := dockerBuildArgv(meta, []string{"--platform", "linux/arm64", "-f", "Dockerfile.alt", "-t", "x:y", "ctx"})
	joined := strings.Join(argv, " ")
	if strings.Contains(joined, "linux/amd64") {
		t.Fatalf("should not inject default platform: %q", joined)
	}
	if !strings.Contains(joined, "-f Dockerfile.alt") {
		t.Fatalf("missing user -f: %q", joined)
	}
	if strings.Count(joined, "-f ") != 1 {
		t.Fatalf("expected one -f, got %q", joined)
	}
	if argv[len(argv)-1] != "ctx" {
		t.Fatalf("expected user context last, got %v", argv)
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
	if meta.Commit == "" || meta.Origin == "" || meta.BuiltAt == "" {
		t.Fatalf("incomplete meta: %+v", meta)
	}
	if meta.DirtyWorktree != "true" && meta.DirtyWorktree != "false" {
		t.Fatalf("dirty-worktree=%q", meta.DirtyWorktree)
	}
}
