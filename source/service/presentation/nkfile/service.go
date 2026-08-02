package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A service is declared by two independent choices: where its NAOKIFILE comes
// from, and where its working tree comes from. The six documented forms are
// every combination of the two:
//
//	--service project        dir  <DIR>
//	--service project        repo <URL> [BRANCH]
//	--service file <PATH>    dir  <DIR>
//	--service file <PATH>    repo <URL> [BRANCH]
//	--service text <CONTENT> dir  <DIR>
//	--service text <CONTENT> repo <URL> [BRANCH]
//
// `project` means "take the NAOKIFILE from the working tree itself"
// (<tree>/.naoki/NAOKIFILE), which is why it needs no argument of its own.
const (
	sourceProject = "project"
	sourceFile    = "file"
	sourceText    = "text"
)

// repoSource is a working tree that does not exist on the developer's machine.
// Unlike a dir, it is materialized by cloning inside the environment — the same
// thing the platform does for a preview or a job.
type repoSource struct {
	url    string
	branch string
}

// serviceSpec is one --service occurrence. Parsing fills everything but text;
// resolveServiceSpecs fills text, because reading a file (or reaching a remote)
// is I/O and keeping it out of the parser is what makes the grammar testable.
type serviceSpec struct {
	source    string
	sourceArg string

	// workdir is the host directory to bind into the environment. Empty exactly
	// when repo is set.
	workdir string
	repo    *repoSource

	// name is the service short name, always derived from the working tree: the
	// directory's base name or the repository's. It is what becomes the slug.
	name  string
	label string

	text string
}

// bound reports whether the service's working tree is a directory on this
// machine, as opposed to a repository cloned inside the environment.
func (s serviceSpec) bound() bool { return s.repo == nil }

func parseServiceFlags(args []string) (specs []serviceSpec, rest []string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--service=") {
			return nil, nil, usageError{msg: "--service takes separate words, not =: " + serviceGrammar}
		}
		if a != "--service" {
			rest = append(rest, a)
			continue
		}
		spec, used, err := parseServiceTokens(args[i+1:])
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, spec)
		i += used
	}
	return specs, rest, nil
}

const serviceGrammar = "--service <project | file <PATH> | text <CONTENT>> <dir <DIR> | repo <URL> [BRANCH]>"

func parseServiceTokens(tokens []string) (serviceSpec, int, error) {
	var spec serviceSpec
	used := 0
	next := func() (string, bool) {
		if used >= len(tokens) {
			return "", false
		}
		v := tokens[used]
		used++
		return v, true
	}
	fail := func(what string) (serviceSpec, int, error) {
		return serviceSpec{}, 0, usageError{msg: what + "\n  want: " + serviceGrammar}
	}

	source, ok := next()
	if !ok {
		return fail("--service is missing its NAOKIFILE source")
	}
	spec.source = source
	switch source {
	case sourceProject:
	case sourceFile, sourceText:
		arg, ok := next()
		if !ok {
			return fail(fmt.Sprintf("--service %s is missing its argument", source))
		}
		spec.sourceArg = arg
	default:
		return fail(fmt.Sprintf("unknown NAOKIFILE source %q", source))
	}

	origin, ok := next()
	if !ok {
		return fail("--service is missing its working tree (dir or repo)")
	}
	switch origin {
	case "dir":
		dir, ok := next()
		if !ok {
			return fail("--service … dir is missing its path")
		}
		spec.workdir = absOrSelf(dir)
		spec.name = filepath.Base(filepath.Clean(spec.workdir))
	case "repo":
		url, ok := next()
		if !ok {
			return fail("--service … repo is missing its URL")
		}
		spec.repo = &repoSource{url: url}
		// BRANCH is optional and positional. Every command that takes --service
		// takes no positional arguments of its own, so a bare word here can only
		// be the branch; a flag ends the form.
		if used < len(tokens) && !strings.HasPrefix(tokens[used], "-") {
			spec.repo.branch = tokens[used]
			used++
		}
		spec.name = repositoryName(url)
	default:
		return fail(fmt.Sprintf("unknown working tree source %q", origin))
	}

	if spec.name == "" || spec.name == "." || spec.name == string(filepath.Separator) {
		return fail("cannot derive a service name from the working tree")
	}
	return spec, used, nil
}

// defaultServiceSpec is what a runtime command uses when the user named no
// service: the project rooted at the current directory.
func defaultServiceSpec() (serviceSpec, error) {
	spec, _, err := parseServiceTokens([]string{sourceProject, "dir", "."})
	return spec, err
}

func resolveServiceSpecs(specs []serviceSpec) ([]serviceSpec, error) {
	out := make([]serviceSpec, 0, len(specs))
	for i, spec := range specs {
		switch spec.source {
		case sourceText:
			spec.text = spec.sourceArg
			spec.label = fmt.Sprintf("<text %d>", i)
		case sourceFile:
			text, path, err := readInput(spec.sourceArg)
			if err != nil {
				return nil, err
			}
			spec.text = string(text)
			spec.label = path
		case sourceProject:
			text, label, err := projectNaokifile(spec)
			if err != nil {
				return nil, err
			}
			spec.text = text
			spec.label = label
		}
		out = append(out, spec)
	}
	return out, nil
}

// projectNaokifile reads <tree>/.naoki/NAOKIFILE. For a repo the tree does not
// exist yet, so it is fetched into a temporary shallow clone that is discarded
// immediately — the environment does its own clone later, and this one exists
// only so the offline commands can see the document before anything boots.
func projectNaokifile(spec serviceSpec) (text, label string, err error) {
	if spec.bound() {
		path := filepath.Join(spec.workdir, naokiDir, naokifileName)
		raw, path, err := readInput(path)
		return string(raw), path, err
	}
	tmp, err := os.MkdirTemp("", "nkfile-naokifile-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)

	args := []string{"clone", "--depth=1", "--no-checkout", "--filter=blob:none", "--quiet"}
	if spec.repo.branch != "" {
		args = append(args, "--branch", spec.repo.branch)
	}
	args = append(args, spec.repo.url, tmp)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("read NAOKIFILE from %s: git clone: %w\n%s", spec.repo.url, err, strings.TrimSpace(string(out)))
	}
	rel := naokiDir + "/" + naokifileName
	checkout := exec.Command("git", "-C", tmp, "checkout", "HEAD", "--", rel)
	if out, err := checkout.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("read %s from %s: %w\n%s", rel, spec.repo.url, err, strings.TrimSpace(string(out)))
	}
	raw, err := os.ReadFile(filepath.Join(tmp, naokiDir, naokifileName))
	if err != nil {
		return "", "", err
	}
	return string(raw), spec.repo.url + ":" + rel, nil
}

const (
	naokiDir      = ".naoki"
	naokifileName = "NAOKIFILE"
)

// repositoryName is the last path segment of a clone URL, with .git and any
// trailing slash removed. It handles both scp-style (git@host:org/repo.git) and
// URL-style remotes, because both are things people paste.
func repositoryName(url string) string {
	trimmed := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(url), "/"), ".git")
	if i := strings.LastIndexAny(trimmed, "/:"); i >= 0 {
		trimmed = trimmed[i+1:]
	}
	return trimmed
}
