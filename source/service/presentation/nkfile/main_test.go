package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	envlib "naokiagents/service/core/application/library/environments"
)

// ── argv grammar ────────────────────────────────────────────────────────────

func TestParseGlobalFlagsStopAtKeyword(t *testing.T) {
	inv, rest, err := parseGlobalFlags([]string{"-p", "stack-a", "-t", "api", "exec", "SETUP"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.project != "stack-a" || inv.target != "api" {
		t.Fatalf("invocation=%+v", inv)
	}
	if strings.Join(rest, " ") != "exec SETUP" {
		t.Fatalf("rest=%v", rest)
	}
}

func TestParseGlobalFlagsLeavesCommandFlagsAlone(t *testing.T) {
	// --target is the NKI tier and belongs to the command, not to the context.
	inv, rest, err := parseGlobalFlags([]string{"plan", "--target", "preview"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.target != "" {
		t.Fatalf("global -t must not swallow --target: %+v", inv)
	}
	if strings.Join(rest, " ") != "plan --target preview" {
		t.Fatalf("rest=%v", rest)
	}
}

func TestParseServiceTokensAllSixForms(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
		want   serviceSpec
		used   int
	}{
		{"project dir", []string{"project", "dir", "/repos/api"},
			serviceSpec{source: sourceProject, workdir: "/repos/api", name: "api"}, 3},
		{"project repo", []string{"project", "repo", "git@github.com:acme/web.git"},
			serviceSpec{source: sourceProject, repo: &repoSource{url: "git@github.com:acme/web.git"}, name: "web"}, 3},
		{"project repo branch", []string{"project", "repo", "https://example.com/acme/web.git", "release"},
			serviceSpec{source: sourceProject, repo: &repoSource{url: "https://example.com/acme/web.git", branch: "release"}, name: "web"}, 4},
		{"file dir", []string{"file", "/tmp/NAOKIFILE", "dir", "/repos/api"},
			serviceSpec{source: sourceFile, sourceArg: "/tmp/NAOKIFILE", workdir: "/repos/api", name: "api"}, 4},
		{"file repo", []string{"file", "/tmp/NAOKIFILE", "repo", "https://example.com/acme/api"},
			serviceSpec{source: sourceFile, sourceArg: "/tmp/NAOKIFILE", repo: &repoSource{url: "https://example.com/acme/api"}, name: "api"}, 4},
		{"text dir", []string{"text", "TAG: x", "dir", "/repos/api"},
			serviceSpec{source: sourceText, sourceArg: "TAG: x", workdir: "/repos/api", name: "api"}, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, used, err := parseServiceTokens(tc.tokens)
			if err != nil {
				t.Fatal(err)
			}
			if used != tc.used {
				t.Fatalf("used=%d want=%d", used, tc.used)
			}
			if got.source != tc.want.source || got.sourceArg != tc.want.sourceArg || got.name != tc.want.name {
				t.Fatalf("got=%+v want=%+v", got, tc.want)
			}
			if got.workdir != tc.want.workdir {
				t.Fatalf("workdir=%q want=%q", got.workdir, tc.want.workdir)
			}
			if (got.repo == nil) != (tc.want.repo == nil) {
				t.Fatalf("repo=%+v want=%+v", got.repo, tc.want.repo)
			}
			if got.repo != nil && *got.repo != *tc.want.repo {
				t.Fatalf("repo=%+v want=%+v", *got.repo, *tc.want.repo)
			}
		})
	}
}

// A repo URL is followed by an optional branch, so the parser must not eat the
// next --service as if it were one.
func TestParseServiceFlagsRepoDoesNotSwallowNextService(t *testing.T) {
	specs, rest, err := parseServiceFlags([]string{
		"--service", "project", "repo", "https://example.com/a.git",
		"--service", "project", "dir", "/repos/b",
		"--proxy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 {
		t.Fatalf("specs=%d %+v", len(specs), specs)
	}
	if specs[0].repo.branch != "" || specs[0].name != "a" || specs[1].name != "b" {
		t.Fatalf("specs=%+v %+v", specs[0], specs[1])
	}
	if strings.Join(rest, " ") != "--proxy" {
		t.Fatalf("rest=%v", rest)
	}
}

func TestParseServiceTokensRejectsUnknownForms(t *testing.T) {
	for _, tokens := range [][]string{
		{"project"},
		{"project", "dir"},
		{"blob", "dir", "/x"},
		{"file", "/tmp/f", "clone", "/x"},
	} {
		if _, _, err := parseServiceTokens(tokens); err == nil {
			t.Fatalf("%v: expected a usage error", tokens)
		}
	}
}

func TestParseProxyFlagForms(t *testing.T) {
	cases := []struct {
		args []string
		host string
		port int
	}{
		{[]string{"--proxy"}, defaultProxyHost, 0},
		{[]string{"--proxy", "apps.localhost:0"}, "apps.localhost", 0},
		{[]string{"--proxy", "apps.localhost:12000"}, "apps.localhost", 12000},
		{[]string{"--proxy=apps.localhost"}, "apps.localhost", 0},
	}
	for _, tc := range cases {
		spec, _, err := parseProxyFlag(tc.args)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if spec.host != tc.host || spec.port != tc.port {
			t.Fatalf("%v → %+v want host=%q port=%d", tc.args, spec, tc.host, tc.port)
		}
	}
	// A bare --proxy followed by a flag must not consume the flag.
	spec, rest, err := parseProxyFlag([]string{"--proxy", "--target", "preview"})
	if err != nil {
		t.Fatal(err)
	}
	if spec.host != defaultProxyHost || strings.Join(rest, " ") != "--target preview" {
		t.Fatalf("spec=%+v rest=%v", spec, rest)
	}
	if _, _, err := parseProxyFlag([]string{"--proxy", "h:notaport"}); err == nil {
		t.Fatal("expected an error for a non-numeric proxy port")
	}
}

func TestParseTierFlagRejectsUnknownTier(t *testing.T) {
	if _, _, err := parseTierFlag([]string{"--target", "staging"}); err == nil {
		t.Fatal("expected an error for an unknown tier")
	}
	tier, rest, err := parseTierFlag([]string{"--target", "preview", "--proxy"})
	if err != nil || tier != "preview" || strings.Join(rest, " ") != "--proxy" {
		t.Fatalf("tier=%q rest=%v err=%v", tier, rest, err)
	}
}

func TestRepositoryName(t *testing.T) {
	cases := map[string]string{
		"git@github.com:acme/yasui-edge-gateway.git": "yasui-edge-gateway",
		"https://github.com/acme/api.git":            "api",
		"https://github.com/acme/api/":               "api",
		"ssh://git@host:2222/acme/web.git":           "web",
	}
	for url, want := range cases {
		if got := repositoryName(url); got != want {
			t.Fatalf("%s → %q want %q", url, got, want)
		}
	}
}

// ── plan ────────────────────────────────────────────────────────────────────

// Behind a local proxy the public host must be the slug and nothing else. A
// RouteID is a fresh UUID on every resolve, so using it would mean `plan` prints
// a URL `up` never serves — and a different one on every boot.
func TestPlanProxyAddressesServicesBySlugOnAsharedPort(t *testing.T) {
	dir := t.TempDir()
	web := writeServiceAt(t, dir, "web", "3000", "true")
	api := writeServiceAt(t, dir, "api", "8080", "true")
	args := []string{
		"--service", "project", "dir", web,
		"--service", "project", "dir", api,
		"--proxy", "service.localhost:12000",
	}

	gf, rest, err := parseGroupFlags(args)
	if err != nil || len(rest) > 0 {
		t.Fatalf("rest=%v err=%v", rest, err)
	}
	plan, _, err := buildPlanParts(gf)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Services) != 2 {
		t.Fatalf("services=%d", len(plan.Services))
	}
	for _, service := range plan.Services {
		want := "http://" + service.Slug + ".service.localhost:12000"
		if service.PublicURL != want {
			t.Fatalf("%s public URL=%q want=%q", service.Slug, service.PublicURL, want)
		}
		prefix := "NKI__SERVICE__" + strings.ToUpper(service.Slug) + "__"
		if plan.NKI[prefix+"URL"] != want || plan.NKI[prefix+"PORT"] != "12000" {
			t.Fatalf("%s public NKI=%q port=%q", service.Slug, plan.NKI[prefix+"URL"], plan.NKI[prefix+"PORT"])
		}
	}

	// The same argv, resolved again, must produce the same URLs.
	again, _, err := parseGroupFlags(args)
	if err != nil {
		t.Fatal(err)
	}
	rerun, _, err := buildPlanParts(again)
	if err != nil {
		t.Fatal(err)
	}
	for i, service := range plan.Services {
		if rerun.Services[i].PublicURL != service.PublicURL {
			t.Fatalf("%s URL changed between resolves: %q → %q", service.Slug, service.PublicURL, rerun.Services[i].PublicURL)
		}
	}
}

func TestPlanWithoutProxyOnlyMaterializesNetworkNKI(t *testing.T) {
	web := writeService(t, "web", "3000", "true")
	gf, _, err := parseGroupFlags([]string{"--service", "project", "dir", web})
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err := buildPlanParts(gf)
	if err != nil {
		t.Fatal(err)
	}
	service := plan.Services[0]
	if service.PublicURL != "" {
		t.Fatalf("public URL without proxy=%q", service.PublicURL)
	}
	if _, ok := plan.NKI["NKI__SERVICE__WEB__URL"]; ok {
		t.Fatalf("public NKI URL must not be synthesized without proxy: %#v", plan.NKI)
	}
	if plan.NKI["NKI__SERVICE__WEB__NET_URL"] != "http://web:3000" {
		t.Fatalf("network NKI=%#v", plan.NKI)
	}
}

// A bare --proxy has to end up as a real port, or `up` would publish one thing
// while the services' NKI variables advertise another.
func TestPlanBareProxyResolvesToAConcretePort(t *testing.T) {
	web := writeService(t, "web", "3000", "true")
	gf, _, err := parseGroupFlags([]string{"--service", "project", "dir", web, "--proxy"})
	if err != nil {
		t.Fatal(err)
	}
	if gf.proxy == nil || gf.proxy.Port <= 0 {
		t.Fatalf("proxy=%+v", gf.proxy)
	}
	plan, _, err := buildPlanParts(gf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(plan.Services[0].PublicURL, ":"+strconv.Itoa(gf.proxy.Port)) {
		t.Fatalf("public URL=%q proxy=%+v", plan.Services[0].PublicURL, gf.proxy)
	}
}

func TestPlanTextServiceNeedsNoFileOnDisk(t *testing.T) {
	gf, _, err := parseGroupFlags([]string{"--service", "text", naokifileText("web", "3000", "true"), "dir", "/tmp/does-not-exist"})
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err := buildPlanParts(gf)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Services) != 1 || plan.Services[0].Slug != "web" {
		t.Fatalf("plan=%+v", plan.Services)
	}
}

// ── compose materialization ─────────────────────────────────────────────────

func TestComposeServiceBindsDirAndLeavesRepoToClone(t *testing.T) {
	root := writeService(t, "web", "3000", "true")
	gf, _, err := parseGroupFlags([]string{"--service", "project", "dir", root})
	if err != nil {
		t.Fatal(err)
	}
	plan, res, err := buildPlanParts(gf)
	if err != nil {
		t.Fatal(err)
	}
	ws := envlib.Service{ShortName: res.Group.Workspaces[0].ShortName, Naoki: res.Group.Workspaces[0].Naoki}
	svc := composeServiceFor(gf.services[0], ws, plan.Services[0], "img", "proj", false)
	if len(svc.Volumes) != 1 || !strings.HasPrefix(svc.Volumes[0], root+":") {
		t.Fatalf("dir service must bind its tree: %v", svc.Volumes)
	}
	if svc.Labels[labelNaokifile] == "" {
		t.Fatal("the NAOKIFILE must travel with the container")
	}
	if svc.WorkingDir != "/workspace" || !strings.HasSuffix(svc.Volumes[0], ":/workspace") {
		t.Fatalf("mount point and working dir must agree: %q %v", svc.WorkingDir, svc.Volumes)
	}

	repoSpec := gf.services[0]
	repoSpec.workdir = ""
	repoSpec.repo = &repoSource{url: "https://example.com/a.git"}
	svc = composeServiceFor(repoSpec, ws, plan.Services[0], "img", "proj", false)
	if len(svc.Volumes) != 0 {
		t.Fatalf("repo service must not bind a host path: %v", svc.Volumes)
	}
}

func TestProxyAddonPublishesOneSharedPortAndRoutesEveryService(t *testing.T) {
	plan := planResult{Services: []servicePlan{
		{Slug: "api", Routed: true, RouteID: "11111111-1111-7111-8111-111111111111", ContainerPort: 8080, PublicURL: "http://api.apps.localhost:12007"},
		{Slug: "web", Routed: true, RouteID: "22222222-2222-7222-8222-222222222222", ContainerPort: 3000, PublicURL: "http://web.apps.localhost:12007"},
		{Slug: "worker", Routed: false},
	}}
	proxy := proxyService(plan, "apps.localhost", 12007)
	if len(proxy.Ports) != 1 || proxy.Ports[0] != "127.0.0.1:12007:8080" {
		t.Fatalf("proxy ports=%v", proxy.Ports)
	}
	command := strings.Join(proxy.Command, " ")
	for _, want := range []string{
		"listen 8080 default_server",
		"api.apps.localhost",
		"proxy_pass http://api:8080",
		"web.apps.localhost",
		"proxy_pass http://web:3000",
		"/usr/share/nginx/html/index.html",
		"<code>api</code>",
		"http://api.apps.localhost:12007",
		"<code>web</code>",
		"nki.service",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("proxy command missing %q:\n%s", want, command)
		}
	}
	if strings.Contains(command, "worker") || strings.Contains(command, ".naoki.localhost") {
		t.Fatalf("proxy contains an internal service or platform hostname:\n%s", command)
	}
	// Apex must win over the first app: default_server appears before any
	// service server_name, so localhost never accidentally serves api/web.
	defaultAt := strings.Index(command, "default_server")
	apiAt := strings.Index(command, "server_name api.apps.localhost")
	if defaultAt < 0 || apiAt < 0 || defaultAt > apiAt {
		t.Fatalf("apex default_server must precede service vhosts: default=%d api=%d", defaultAt, apiAt)
	}
}

func TestWriteComposePreservesDollarValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yaml")
	services := map[string]composeService{
		"web": {
			Image:       "example/web:test",
			Environment: map[string]string{"PEER": "${NKI__SERVICE__API__NET_URL}"},
			Command:     []string{"echo $host"},
		},
	}
	if err := writeCompose(path, "test", services); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"$${NKI__SERVICE__API__NET_URL}", "$$host"} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose missing escaped literal %q:\n%s", want, text)
		}
	}
}

// ── lifecycle ───────────────────────────────────────────────────────────────

func TestLifecycleUpExecDownWithFakeDocker(t *testing.T) {
	root := t.TempDir()
	web := writeServiceAt(t, root, "web", "3000", "echo setup-web")
	t.Setenv("NKFILE_PROJECT", "test-project")
	logPath := filepath.Join(root, "docker.log")
	composeCapture := filepath.Join(root, "compose-capture.yaml")
	installFakeDocker(t, root, logPath, composeCapture, fakeService{slug: "web", port: "3000", setup: "echo setup-web"})

	if err := runUp(invocation{}, []string{"--service", "project", "dir", web}); err != nil {
		t.Fatalf("up: %v", err)
	}
	compose, err := os.ReadFile(composeCapture)
	if err != nil {
		t.Fatal(err)
	}
	text := string(compose)
	for _, want := range []string{"services:", "web:", composeLiteral(composeControlCommand), "127.0.0.1::3000", labelNaokifile} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose missing %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".nkfile")); !os.IsNotExist(err) {
		t.Fatalf("up must not create runtime state on disk, stat err=%v", err)
	}

	if err := runExec(invocation{target: "web"}, []string{"RUN"}); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if err := runDown(invocation{}, nil); err != nil {
		t.Fatalf("down: %v", err)
	}

	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logged)
	for _, want := range []string{
		"up -d --remove-orphans",
		"exec -w /workspace cidweb /bin/sh -c echo setup-web",
		"cidweb /bin/sh -c echo run-web",
		"container rm -f cidweb",
		"network rm netid",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("docker log missing %q:\n%s", want, logText)
		}
	}
}

// Without -t, exec is a group operation: every service that declares the script
// runs it. That is what makes `up` then `exec RUN` bring a whole group to life
// in two commands instead of one terminal per service.
func TestExecWithoutATargetRunsTheScriptInEveryServiceThatDeclaresIt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NKFILE_PROJECT", "test-project")
	logPath := filepath.Join(root, "docker.log")
	installFakeDocker(t, root, logPath, filepath.Join(root, "compose.yaml"),
		fakeService{slug: "web", port: "3000", setup: "echo setup-web"},
		fakeService{slug: "api", port: "8080", setup: "echo setup-api"},
		fakeService{slug: "worker", port: "9000", setup: "echo setup-worker", noRun: true},
	)

	if err := runExec(invocation{}, []string{"RUN"}); err != nil {
		t.Fatalf("exec: %v", err)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logged)
	for _, want := range []string{
		"cidweb /bin/sh -c echo run-web",
		"cidapi /bin/sh -c echo run-api",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("docker log missing %q:\n%s", want, logText)
		}
	}
	// A worker with no RUN is a normal member of a group, not a broken one.
	if strings.Contains(logText, "cidworker /bin/sh -c") {
		t.Fatalf("worker declares no RUN and must be skipped:\n%s", logText)
	}
	// Every process the fan-out starts is tagged, because killing the docker
	// client does not kill what it launched inside the container.
	if !strings.Contains(logText, "-e "+execTagVar+"=") {
		t.Fatalf("fan-out must tag its processes:\n%s", logText)
	}
}

func TestExecFailsWhenNoServiceDeclaresTheScript(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NKFILE_PROJECT", "test-project")
	installFakeDocker(t, root, filepath.Join(root, "docker.log"), filepath.Join(root, "compose.yaml"),
		fakeService{slug: "web", port: "3000", setup: "echo setup-web", noRun: true},
	)
	err := runExec(invocation{}, []string{"RUN"})
	if err == nil || !strings.Contains(err.Error(), "no service") {
		t.Fatalf("err=%v", err)
	}
}

// Naming a service explicitly is a claim that it has the script. Skipping there
// would silently do nothing and report success.
func TestExecWithATargetFailsOnAnUndeclaredScript(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NKFILE_PROJECT", "test-project")
	installFakeDocker(t, root, filepath.Join(root, "docker.log"), filepath.Join(root, "compose.yaml"),
		fakeService{slug: "web", port: "3000", setup: "echo setup-web", noRun: true},
	)
	err := runExec(invocation{target: "web"}, []string{"RUN"})
	if err == nil || !strings.Contains(err.Error(), "not declared by web") {
		t.Fatalf("err=%v", err)
	}
}

func TestUpRejectsATargetService(t *testing.T) {
	err := runUp(invocation{target: "web"}, nil)
	if err == nil || !strings.Contains(err.Error(), "whole group") {
		t.Fatalf("err=%v", err)
	}
}

// ── script run ──────────────────────────────────────────────────────────────

func TestScriptRunLocallyExecutesOnTheHost(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	script := filepath.Join(dir, "deploy.yml")
	body := "- SET: OUT=" + marker + "\n- RUN: touch ${OUT}\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runScriptRun(invocation{}, []string{script}); err != nil {
		t.Fatalf("script run: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the script did not run on the host: %v", err)
	}
}

func TestScriptRunLocallyReportsAFailingCommand(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fail.yml")
	if err := os.WriteFile(script, []byte("- RUN: exit 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runScriptRun(invocation{}, []string{script})
	if err == nil {
		t.Fatal("a failing RUN must fail the command")
	}
	if exitCode(err) != 1 {
		t.Fatalf("exit code=%d", exitCode(err))
	}
}

func TestRestoreInvocationDirAfterGoRunC(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(original) })
	invocationDir := t.TempDir()
	t.Setenv("PWD", invocationDir)
	if err := restoreInvocationDir(); err != nil {
		t.Fatal(err)
	}
	got, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got != invocationDir {
		t.Fatalf("cwd=%q want=%q", got, invocationDir)
	}
}

// ── end-to-end through the real binary ──────────────────────────────────────

func TestNkfileCLILintAndPlan(t *testing.T) {
	repo := repoRoot(t)
	dir := t.TempDir()
	web := writeServiceAt(t, dir, "web", "3000", "echo setup-web")
	api := writeServiceAt(t, dir, "api", "8080", "echo setup-api")
	run := nkfileRunner(t, repo)

	out, stderr, err := run("lint", web)
	if err != nil {
		t.Fatalf("lint: %v\nstderr=%s", err, stderr)
	}
	if !strings.Contains(out, "fingerprint=") {
		t.Fatalf("lint output: %q", out)
	}

	out, stderr, err = run("plan",
		"--service", "project", "dir", web,
		"--service", "project", "dir", api,
		"--target", "preview", "--proxy", "apps.localhost:12345")
	if err != nil {
		t.Fatalf("plan: %v\nstderr=%s\nstdout=%s", err, stderr, out)
	}
	var plan planResult
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatalf("plan json: %v", err)
	}
	if len(plan.Services) != 2 {
		t.Fatalf("services=%d", len(plan.Services))
	}
	for _, service := range plan.Services {
		if !strings.HasSuffix(service.PublicURL, ".apps.localhost:12345") {
			t.Fatalf("%s public URL=%q", service.Slug, service.PublicURL)
		}
	}
}

func TestNkfileCLIRejectsDockerCommands(t *testing.T) {
	run := nkfileRunner(t, repoRoot(t))
	for _, cmd := range []string{"ps", "logs"} {
		_, stderr, err := run(cmd)
		if err == nil {
			t.Fatalf("%s must not be an nkfile command", cmd)
		}
		if !strings.Contains(stderr, "docker "+cmd) {
			t.Fatalf("%s stderr=%q", cmd, stderr)
		}
	}
}

// ── helpers ─────────────────────────────────────────────────────────────────

func naokifileText(slug, port, setup string) string {
	return `COMPILER: "1.0"
TAG: ` + slug + `
IMAGE:
  NAME: naoki/` + slug + `
  BASE: alpine:3.20
  WORKDIR: /workspace
  PORTS:
    - "${nki.service.` + slug + `.port}:` + port + `"
  BUILD:
    - RUN: true
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: ` + setup + `
    RUN:
      - RUN: echo run-` + slug + `
`
}

func writeService(t *testing.T, slug, port, setup string) string {
	t.Helper()
	return writeServiceAt(t, t.TempDir(), slug, port, setup)
}

func writeServiceAt(t *testing.T, parent, slug, port, setup string) string {
	t.Helper()
	root := filepath.Join(parent, slug)
	if err := os.MkdirAll(filepath.Join(root, naokiDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, naokiDir, naokifileName), []byte(naokifileText(slug, port, setup)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// fakeService is one container the stub docker will report for the project.
type fakeService struct {
	slug  string
	port  string
	setup string
	// noRun drops WORKFLOWS.SCRIPTS.RUN, which is what a worker in a real group
	// looks like next to a web server.
	noRun bool
}

func installFakeDocker(t *testing.T, dir, logPath, composeCapture string, services ...fakeService) {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	var ids []string
	var cases strings.Builder
	for _, svc := range services {
		id := "cid" + svc.slug
		ids = append(ids, id)
		text := naokifileText(svc.slug, svc.port, svc.setup)
		if svc.noRun {
			text = text[:strings.Index(text, "    RUN:\n")]
		}
		inspect := `[{"Id":"` + id + `","Name":"/test-project-` + svc.slug + `-1","Config":{"Image":"example/` + svc.slug + `:test","Labels":{` +
			`"` + labelService + `":"` + svc.slug + `",` +
			`"` + labelNaokifile + `":` + jsonString(text) + `,` +
			`"` + labelWorkdir + `":"/workspace",` +
			`"` + labelRouteID + `":"route-` + svc.slug + `",` +
			`"` + labelContainerPort + `":"` + svc.port + `",` +
			`"` + labelRouted + `":"true",` +
			`"com.docker.compose.project":"test-project"}},` +
			`"NetworkSettings":{"Ports":{"` + svc.port + `/tcp":[{"HostIp":"127.0.0.1","HostPort":"49123"}]}},` +
			`"State":{"Running":true,"Status":"running","ExitCode":0}}]`
		fmt.Fprintf(&cases, "  'inspect %s') printf '%%s\\n' %s ;;\n", id, shellQuote(inspect))
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> " + shellQuote(logPath) + "\n" +
		"case \"$*\" in\n" +
		"  image\\ inspect\\ *) exit 0 ;;\n" +
		"  compose\\ -f\\ *\\ -p\\ test-project\\ up\\ -d\\ --remove-orphans) cp \"$3\" " + shellQuote(composeCapture) + " ;;\n" +
		"  'container ls -a --filter label=com.docker.compose.project=test-project --format {{.ID}}') printf '%s\\n' " + shellQuote(strings.Join(ids, "\n")) + " ;;\n" +
		cases.String() +
		"  'network ls --filter label=com.docker.compose.project=test-project --format {{.ID}}') printf '%s\\n' netid ;;\n" +
		"esac\n"
	path := filepath.Join(bin, "docker")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func jsonString(value string) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func nkfileRunner(t *testing.T, root string) func(args ...string) (string, string, error) {
	t.Helper()
	mod := filepath.Join(root, "source/service/presentation/nkfile")
	return func(args ...string) (string, string, error) {
		cmd := exec.Command("go", append([]string{"run", "."}, args...)...)
		cmd.Dir = mod
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "../../../.."))
}
