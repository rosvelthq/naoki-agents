// Command build-docker runs `docker build` from the repo root and auto-injects
// BUILD_* imprint args for GET /healthz?meta=signature.
//
// Usage:
//
//	go run -C scripts/service/build-docker . -t <image>:<tag>
//	go run -C scripts/service/build-docker . --platform linux/amd64 -t <image>:<tag>
//
// Defaults: context `.`, `-f Dockerfile`, `--platform linux/amd64` when omitted.
// Extra args are forwarded to `docker build` after the imprint build-args.
package main

import (
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	printArgs, dockerArgs, err := parseArgs(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		usage()
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		usage()
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		fail(err)
	}

	meta, err := Collect(root)
	if err != nil {
		fail(err)
	}

	argv := dockerBuildArgv(meta, dockerArgs)
	fmt.Fprintf(os.Stderr, "build-docker: origin=%s commit=%s branch=%s dirty-worktree=%s built-at=%s\n",
		meta.Origin, short(meta.Commit), meta.Branch, meta.DirtyWorktree, meta.BuiltAt)

	if printArgs {
		fmt.Println(strings.Join(argv, " "))
		return
	}

	cmd := exec.Command("docker", argv...)
	cmd.Dir = root
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fail(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: build-docker [docker build flags...]")
	fmt.Fprintln(os.Stderr, "  Auto-collects git/host imprint and passes BUILD_* --build-arg values.")
	fmt.Fprintln(os.Stderr, "  Example: go run -C scripts/service/build-docker . -t repo:sha")
	fmt.Fprintln(os.Stderr, "  -print-args  print docker argv and exit (no docker)")
}

// parseArgs peels our flags; everything else is forwarded to docker build
// (including -t / --platform).
func parseArgs(args []string) (printArgs bool, dockerArgs []string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			return false, nil, flag.ErrHelp
		case "-print-args", "--print-args":
			printArgs = true
		case "--":
			dockerArgs = append(dockerArgs, args[i+1:]...)
			return printArgs, dockerArgs, nil
		default:
			dockerArgs = append(dockerArgs, args[i:]...)
			return printArgs, dockerArgs, nil
		}
	}
	return printArgs, dockerArgs, nil
}

// Meta is the imprint passed as Docker BUILD_* args.
type Meta struct {
	Commit        string
	Branch        string
	Author        string
	BuiltAt       string
	Origin        string
	DirtyWorktree string // "true" | "false"
}

// Collect reads git + host (and GITHUB_* when present).
func Collect(root string) (Meta, error) {
	commit, err := gitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		return Meta{}, err
	}

	branch := strings.TrimSpace(os.Getenv("GITHUB_REF_NAME"))
	if branch == "" {
		branch, err = gitOutput(root, "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return Meta{}, err
		}
	}

	author, err := gitOutput(root, "log", "-1", "--format=%an <%ae>")
	if err != nil {
		return Meta{}, err
	}

	porcelain, err := gitOutput(root, "status", "--porcelain")
	if err != nil {
		return Meta{}, err
	}
	dirty := "false"
	if porcelain != "" {
		dirty = "true"
	}

	return Meta{
		Commit:        commit,
		Branch:        sanitizeLDFlag(branch),
		Author:        base64.StdEncoding.EncodeToString([]byte(author)),
		BuiltAt:       time.Now().UTC().Format(time.RFC3339),
		Origin:        sanitizeLDFlag(resolveOrigin()),
		DirtyWorktree: dirty,
	}, nil
}

func resolveOrigin() string {
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		return "GHA"
	}
	if v := strings.TrimSpace(os.Getenv("BUILD_ORIGIN")); v != "" {
		return v
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "unknown"
	}
	if i := strings.IndexByte(host, '.'); i > 0 {
		return host[:i]
	}
	return host
}

// sanitizeLDFlag strips spaces so go -X / docker ARG stay one token.
func sanitizeLDFlag(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), " ", "_")
}

func dockerBuildArgv(meta Meta, userArgs []string) []string {
	argv := []string{"build"}
	argv = append(argv,
		"--build-arg", "BUILD_COMMIT="+meta.Commit,
		"--build-arg", "BUILD_BRANCH="+meta.Branch,
		"--build-arg", "BUILD_AUTHOR="+meta.Author,
		"--build-arg", "BUILD_BUILT_AT="+meta.BuiltAt,
		"--build-arg", "BUILD_ORIGIN="+meta.Origin,
		"--build-arg", "BUILD_DIRTY_WORKTREE="+meta.DirtyWorktree,
	)

	hasPlatform, hasFile, hasContext := scanDockerUserArgs(userArgs)
	if !hasPlatform {
		argv = append(argv, "--platform", "linux/amd64")
	}
	if !hasFile {
		argv = append(argv, "-f", "Dockerfile")
	}
	argv = append(argv, userArgs...)
	if !hasContext {
		argv = append(argv, ".")
	}
	return argv
}

func scanDockerUserArgs(userArgs []string) (hasPlatform, hasFile, hasContext bool) {
	for i := 0; i < len(userArgs); i++ {
		a := userArgs[i]
		switch {
		case a == "--platform":
			hasPlatform = true
			i++
		case strings.HasPrefix(a, "--platform="):
			hasPlatform = true
		case a == "-f", a == "--file":
			hasFile = true
			i++
		case strings.HasPrefix(a, "--file="):
			hasFile = true
		case a == "-t", a == "--tag":
			i++
		case strings.HasPrefix(a, "--tag="):
			// value attached
		case a == "--build-arg":
			i++
		case strings.HasPrefix(a, "--build-arg="):
			// value attached
		case strings.HasPrefix(a, "-"):
			// other flags; leave alone
		default:
			hasContext = true
		}
	}
	return hasPlatform, hasFile, hasContext
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git top-level: %w", err)
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func gitOutput(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "build-docker: %v\n", err)
	os.Exit(1)
}
